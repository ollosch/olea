package participation

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/pocketbase/dbx"
	validation "github.com/pocketbase/ozzo-validation/v4"
	"github.com/pocketbase/pocketbase/core"
)

var (
	ErrInvalid = errors.New("invalid participation")
	ErrNotGM   = errors.New("only the game master can do that")
)

func RegisterHooks(app core.App) {
	app.OnRecordValidate("game_memberships").BindFunc(func(e *core.RecordEvent) error {
		if err := validateMembershipSelection(e.App, e.Record); err != nil {
			return err
		}
		return e.Next()
	})
	app.OnRecordValidate("characters").BindFunc(func(e *core.RecordEvent) error {
		if err := validateCharacterOwner(e.App, e.Record); err != nil {
			return err
		}
		return e.Next()
	})
	app.OnRecordUpdateExecute("characters").BindFunc(func(e *core.RecordEvent) error {
		originalApp := e.App
		return e.App.RunInTransaction(func(tx core.App) error {
			e.App = tx
			defer func() { e.App = originalApp }()
			if err := e.Next(); err != nil {
				return err
			}
			return clearCharacterSelections(tx, e.Record.Id, e.Record.GetString("game"), e.Record.GetString("owner"))
		})
	})
	app.OnRecordAfterDeleteSuccess("characters").BindFunc(func(e *core.RecordEvent) error {
		if err := clearCharacterSelections(e.App, e.Record.Id, "", ""); err != nil {
			return err
		}
		return e.Next()
	})
}

func validateMembershipSelection(app core.App, membership *core.Record) error {
	characterID := membership.GetString("selected_character")
	if characterID == "" {
		return nil
	}
	gameID := membership.GetString("game")
	profileID := membership.GetString("profile")
	if gameID == "" || profileID == "" {
		return nil
	}
	character, err := app.FindRecordById("characters", characterID)
	if err != nil {
		return validation.Errors{"selected_character": fmt.Errorf("character not found")}
	}
	if character.GetString("game") != gameID {
		return validation.Errors{"selected_character": fmt.Errorf("character belongs to another game")}
	}
	if character.GetString("owner") != profileID {
		return validation.Errors{"selected_character": fmt.Errorf("character is not owned by this player")}
	}
	return nil
}

func validateCharacterOwner(app core.App, character *core.Record) error {
	ownerID := character.GetString("owner")
	gameID := character.GetString("game")
	if ownerID == "" || gameID == "" {
		return nil
	}
	_, err := findMembership(app, gameID, ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return validation.Errors{"owner": fmt.Errorf("the owner must be a member of the game")}
	}
	return err
}

func Join(app core.App, gameID, profileID string) (*core.Record, error) {
	if gameID == "" || profileID == "" {
		return nil, fmt.Errorf("%w: a game and profile are required", ErrInvalid)
	}
	var membership *core.Record
	err := app.RunInTransaction(func(tx core.App) error {
		if _, err := tx.FindRecordById("games", gameID); err != nil {
			return fmt.Errorf("%w: game not found", ErrInvalid)
		}
		if _, err := tx.FindRecordById("profiles", profileID); err != nil {
			return fmt.Errorf("%w: profile not found", ErrInvalid)
		}
		existing, err := findMembership(tx, gameID, profileID)
		if err == nil {
			membership = existing
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		collection, err := tx.FindCollectionByNameOrId("game_memberships")
		if err != nil {
			return err
		}
		membership = core.NewRecord(collection)
		membership.Set("game", gameID)
		membership.Set("profile", profileID)
		return tx.Save(membership)
	})
	if err != nil {
		return nil, err
	}
	return membership, nil
}

func SelectCharacter(app core.App, gameID, profileID, characterID string) error {
	if gameID == "" || profileID == "" {
		return fmt.Errorf("%w: a game and profile are required", ErrInvalid)
	}
	return app.RunInTransaction(func(tx core.App) error {
		membership, err := findMembership(tx, gameID, profileID)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: join the game before selecting a character", ErrInvalid)
		}
		if err != nil {
			return err
		}
		if characterID != "" {
			if err := validateSelectedCharacter(tx, gameID, profileID, characterID); err != nil {
				return err
			}
		}
		membership.Set("selected_character", characterID)
		return tx.Save(membership)
	})
}

func validateSelectedCharacter(app core.App, gameID, profileID, characterID string) error {
	character, err := app.FindRecordById("characters", characterID)
	if err != nil {
		return fmt.Errorf("%w: character not found", ErrInvalid)
	}
	if character.GetString("game") != gameID {
		return fmt.Errorf("%w: character belongs to another game", ErrInvalid)
	}
	if character.GetString("owner") != profileID {
		return fmt.Errorf("%w: character is not owned by this player", ErrInvalid)
	}
	return nil
}

func findMembership(app core.App, gameID, profileID string) (*core.Record, error) {
	return app.FindFirstRecordByFilter(
		"game_memberships",
		"game = {:game} && profile = {:profile}",
		dbx.Params{"game": gameID, "profile": profileID},
	)
}

type AssignRequest struct {
	Game      string `json:"game"`
	GM        string `json:"gm"`
	Character string `json:"character"`
	Profile   string `json:"profile"`
}

func AssignCharacter(app core.App, request AssignRequest) error {
	if request.Game == "" || request.GM == "" || request.Character == "" {
		return fmt.Errorf("%w: a game, game master, and character are required", ErrInvalid)
	}
	return app.RunInTransaction(func(tx core.App) error {
		game, err := tx.FindRecordById("games", request.Game)
		if err != nil {
			return fmt.Errorf("%w: game not found", ErrInvalid)
		}
		if game.GetString("gm_profile") != request.GM {
			return ErrNotGM
		}
		character, err := tx.FindRecordById("characters", request.Character)
		if err != nil {
			return fmt.Errorf("%w: character not found", ErrInvalid)
		}
		if character.GetString("game") != request.Game {
			return fmt.Errorf("%w: character belongs to another game", ErrInvalid)
		}
		if request.Profile != "" {
			if _, err := tx.FindRecordById("profiles", request.Profile); err != nil {
				return fmt.Errorf("%w: profile not found", ErrInvalid)
			}
			if _, err := findMembership(tx, request.Game, request.Profile); errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: the owner must be a member of the game", ErrInvalid)
			} else if err != nil {
				return err
			}
		}
		previousOwner := character.GetString("owner")
		character.Set("owner", request.Profile)
		if err := tx.Save(character); err != nil {
			return err
		}
		if previousOwner != request.Profile {
			return clearCharacterSelections(tx, character.Id, request.Game, request.Profile)
		}
		return nil
	})
}

func clearCharacterSelections(app core.App, characterID, keepGameID, keepProfileID string) error {
	memberships, err := app.FindRecordsByFilter(
		"game_memberships",
		"selected_character = {:character}",
		"",
		0,
		0,
		dbx.Params{"character": characterID},
	)
	if err != nil {
		return err
	}
	for _, membership := range memberships {
		if keepProfileID != "" && membership.GetString("profile") == keepProfileID && membership.GetString("game") == keepGameID {
			continue
		}
		membership.Set("selected_character", "")
		if err := app.Save(membership); err != nil {
			return err
		}
	}
	return nil
}

func MarkDead(app core.App, gameID, gmProfileID, characterID string) error {
	if gameID == "" || gmProfileID == "" || characterID == "" {
		return fmt.Errorf("%w: a game, game master, and character are required", ErrInvalid)
	}
	return app.RunInTransaction(func(tx core.App) error {
		game, err := tx.FindRecordById("games", gameID)
		if err != nil {
			return fmt.Errorf("%w: game not found", ErrInvalid)
		}
		if game.GetString("gm_profile") != gmProfileID {
			return ErrNotGM
		}
		character, err := tx.FindRecordById("characters", characterID)
		if err != nil {
			return fmt.Errorf("%w: character not found", ErrInvalid)
		}
		if character.GetString("game") != gameID {
			return fmt.Errorf("%w: character belongs to another game", ErrInvalid)
		}
		character.Set("dead", true)
		return tx.Save(character)
	})
}

func Membership(app core.App, gameID, profileID string) (*core.Record, error) {
	if gameID == "" || profileID == "" {
		return nil, fmt.Errorf("%w: a game and profile are required", ErrInvalid)
	}
	membership, err := findMembership(app, gameID, profileID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: membership not found", ErrInvalid)
	}
	return membership, err
}

func SelectedCharacter(app core.App, gameID, profileID string) (*core.Record, error) {
	membership, err := Membership(app, gameID, profileID)
	if err != nil {
		return nil, err
	}
	characterID := membership.GetString("selected_character")
	if characterID == "" {
		return nil, nil
	}
	return app.FindRecordById("characters", characterID)
}
