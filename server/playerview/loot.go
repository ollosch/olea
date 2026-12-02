package playerview

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"
)

type LootRequest struct {
	Game     string `json:"game"`
	Profile  string `json:"profile"`
	Role     string `json:"role"`
	Name     string `json:"name"`
	Location string `json:"location"`
	Notes    string `json:"notes"`
}

type RevealRequest struct {
	Game    string `json:"game"`
	Profile string `json:"profile"`
	Role    string `json:"role"`
	Loot    string `json:"loot"`
}

func PrepareLoot(app core.App, request LootRequest) (*core.Record, error) {
	a, err := authorize(app, request.Game, request.Profile, request.Role)
	if err != nil {
		return nil, err
	}
	if !a.gm {
		return nil, ErrNotGM
	}
	if request.Name == "" {
		return nil, fmt.Errorf("%w: loot needs a name", ErrInvalid)
	}
	collection, err := app.FindCollectionByNameOrId("stores")
	if err != nil {
		return nil, err
	}
	loot := core.NewRecord(collection)
	loot.Set("game", request.Game)
	loot.Set("kind", "loot")
	loot.Set("name", request.Name)
	loot.Set("location", request.Location)
	loot.Set("notes", request.Notes)
	loot.Set("visible", false)
	if err := app.Save(loot); err != nil {
		return nil, err
	}
	return loot, nil
}

// RevealLoot flips a Loot Store to visible. PocketBase's record realtime
// broadcast then sends an "update" message for the "stores" subscription to
// connected clients in every game; the client shows the popup when it receives
// an update whose record kind is "loot" and visible is true. This is a
// trusted-LAN display rule, not a confidentiality boundary.
func RevealLoot(app core.App, request RevealRequest) (*core.Record, error) {
	var revealed *core.Record
	err := app.RunInTransaction(func(tx core.App) error {
		a, err := authorize(tx, request.Game, request.Profile, request.Role)
		if err != nil {
			return err
		}
		if !a.gm {
			return ErrNotGM
		}
		loot, err := tx.FindRecordById("stores", request.Loot)
		if err != nil {
			return fmt.Errorf("%w: loot not found", ErrInvalid)
		}
		if loot.GetString("game") != request.Game {
			return fmt.Errorf("%w: loot belongs to another game", ErrInvalid)
		}
		if loot.GetString("kind") != "loot" {
			return fmt.Errorf("%w: only loot can be revealed", ErrInvalid)
		}
		if loot.GetBool("visible") {
			revealed = loot
			return nil
		}
		loot.Set("visible", true)
		if err := tx.Save(loot); err != nil {
			return err
		}
		revealed = loot
		return nil
	})
	if err != nil {
		return nil, err
	}
	return revealed, nil
}
