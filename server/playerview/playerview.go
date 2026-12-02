package playerview

import (
	"errors"
	"fmt"
	"sort"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"olise/currency"
	"olise/participation"
)

const (
	RolePlayer = "player"
	RoleGM     = "gm"
)

var (
	ErrInvalid           = errors.New("invalid player view request")
	ErrNotGM             = participation.ErrNotGM
	ErrNoSelection       = errors.New("select a character before moving belongings")
	ErrInaccessibleStore = errors.New("that store is not accessible")
)

type CharacterView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Game  string `json:"game"`
	Owner string `json:"owner"`
	Dead  bool   `json:"dead"`
}

type SpellbookView struct {
	ID        string         `json:"id"`
	Character string         `json:"character"`
	Name      string         `json:"name"`
	Spells    []*core.Record `json:"spells"`
}

type StoreView struct {
	ID            string           `json:"id"`
	Game          string           `json:"game"`
	Kind          string           `json:"kind"`
	Character     string           `json:"character"`
	Name          string           `json:"name"`
	Location      string           `json:"location"`
	Notes         string           `json:"notes"`
	Capacity      float64          `json:"capacity"`
	CapacityKnown bool             `json:"capacityKnown"`
	Balances      map[string]int64 `json:"balances"`
	Visible       bool             `json:"visible"`
	Items         []*core.Record   `json:"items"`
}

type View struct {
	Game              string          `json:"game"`
	Profile           string          `json:"profile"`
	Role              string          `json:"role"`
	SelectedCharacter *CharacterView  `json:"selectedCharacter"`
	Characters        []CharacterView `json:"characters"`
	Stores            []StoreView     `json:"stores"`
	Spellbooks        []SpellbookView `json:"spellbooks"`
}

type access struct {
	game      string
	profile   string
	role      string
	selection string
	gm        bool
}

func authorize(app core.App, gameID, profileID, role string) (*access, error) {
	if gameID == "" || profileID == "" {
		return nil, fmt.Errorf("%w: a game and profile are required", ErrInvalid)
	}
	game, err := app.FindRecordById("games", gameID)
	if err != nil {
		return nil, fmt.Errorf("%w: game not found", ErrInvalid)
	}
	result := &access{game: gameID, profile: profileID, role: role}
	switch role {
	case RolePlayer:
		membership, err := participation.Membership(app, gameID, profileID)
		if err != nil {
			return nil, fmt.Errorf("%w: join the game before viewing player belongings", ErrInvalid)
		}
		result.selection = membership.GetString("selected_character")
	case RoleGM:
		if game.GetString("gm_profile") != profileID {
			return nil, ErrNotGM
		}
		result.gm = true
	default:
		return nil, fmt.Errorf("%w: role must be %q or %q", ErrInvalid, RolePlayer, RoleGM)
	}
	return result, nil
}

func PlayerView(app core.App, gameID, profileID string) (*View, error) {
	a, err := authorize(app, gameID, profileID, RolePlayer)
	if err != nil {
		return nil, err
	}
	return buildView(app, a)
}

func GMView(app core.App, gameID, profileID string) (*View, error) {
	a, err := authorize(app, gameID, profileID, RoleGM)
	if err != nil {
		return nil, err
	}
	return buildView(app, a)
}

func ViewFor(app core.App, gameID, profileID, role string) (*View, error) {
	a, err := authorize(app, gameID, profileID, role)
	if err != nil {
		return nil, err
	}
	return buildView(app, a)
}

func buildView(app core.App, a *access) (*View, error) {
	view := &View{Game: a.game, Profile: a.profile, Role: a.role}

	characters, err := app.FindRecordsByFilter("characters", "game = {:game}", "name,id", 0, 0, dbx.Params{"game": a.game})
	if err != nil {
		return nil, err
	}
	for _, character := range characters {
		if !a.gm && character.GetString("owner") != a.profile {
			continue
		}
		candidate := characterView(character)
		view.Characters = append(view.Characters, candidate)
		if a.selection != "" && character.Id == a.selection {
			view.SelectedCharacter = &candidate
		}
	}

	stores, err := app.FindRecordsByFilter("stores", "game = {:game}", "", 0, 0, dbx.Params{"game": a.game})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(stores, func(i, j int) bool { return storeLess(stores[i], stores[j]) })
	for _, store := range stores {
		if !a.gm && !isPlayerAccessibleStore(store, a.selection) {
			continue
		}
		storeView, err := makeStoreView(app, store)
		if err != nil {
			return nil, err
		}
		view.Stores = append(view.Stores, storeView)
	}

	spellbookCharacters := characterIDs(characters)
	if !a.gm {
		spellbookCharacters = nil
		if a.selection != "" {
			spellbookCharacters = []string{a.selection}
		}
	}
	view.Spellbooks, err = spellbooksFor(app, spellbookCharacters)
	if err != nil {
		return nil, err
	}
	return view, nil
}

func characterView(record *core.Record) CharacterView {
	return CharacterView{
		ID:    record.Id,
		Name:  record.GetString("name"),
		Game:  record.GetString("game"),
		Owner: record.GetString("owner"),
		Dead:  record.GetBool("dead"),
	}
}

func characterIDs(records []*core.Record) []string {
	ids := make([]string, 0, len(records))
	for _, record := range records {
		ids = append(ids, record.Id)
	}
	return ids
}

func makeStoreView(app core.App, record *core.Record) (StoreView, error) {
	balances, err := currency.Decode(record.Get("balances"))
	if err != nil {
		return StoreView{}, err
	}
	items, err := app.FindRecordsByFilter("inventory_items", "store = {:store}", "name,id", 0, 0, dbx.Params{"store": record.Id})
	if err != nil {
		return StoreView{}, err
	}
	return StoreView{
		ID:            record.Id,
		Game:          record.GetString("game"),
		Kind:          record.GetString("kind"),
		Character:     record.GetString("character"),
		Name:          record.GetString("name"),
		Location:      record.GetString("location"),
		Notes:         record.GetString("notes"),
		Capacity:      record.GetFloat("capacity"),
		CapacityKnown: record.GetBool("capacity_known"),
		Balances:      balances,
		Visible:       record.GetBool("visible"),
		Items:         items,
	}, nil
}

func spellbooksFor(app core.App, characterIDs []string) ([]SpellbookView, error) {
	result := []SpellbookView{}
	for _, characterID := range characterIDs {
		books, err := app.FindRecordsByFilter("spellbooks", "character = {:character}", "name,id", 0, 0, dbx.Params{"character": characterID})
		if err != nil {
			return nil, err
		}
		for _, book := range books {
			entries, err := app.FindRecordsByFilter("spellbook_spells", "spellbook = {:book}", "id", 0, 0, dbx.Params{"book": book.Id})
			if err != nil {
				return nil, err
			}
			spells := make([]*core.Record, 0, len(entries))
			for _, entry := range entries {
				spell, err := app.FindRecordById("catalog", entry.GetString("spell"))
				if err != nil {
					continue
				}
				spells = append(spells, spell)
			}
			sort.SliceStable(spells, func(i, j int) bool {
				if spells[i].GetString("name") != spells[j].GetString("name") {
					return spells[i].GetString("name") < spells[j].GetString("name")
				}
				return spells[i].Id < spells[j].Id
			})
			result = append(result, SpellbookView{
				ID:        book.Id,
				Character: book.GetString("character"),
				Name:      book.GetString("name"),
				Spells:    spells,
			})
		}
	}
	return result, nil
}

func isPlayerAccessibleStore(store *core.Record, selectedCharacterID string) bool {
	characterID := store.GetString("character")
	switch store.GetString("kind") {
	case "loot":
		return store.GetBool("visible")
	case "stash":
		return characterID == "" || (selectedCharacterID != "" && characterID == selectedCharacterID)
	case "inventory":
		return selectedCharacterID != "" && characterID == selectedCharacterID
	default:
		return false
	}
}

func storeKindRank(store *core.Record) int {
	switch store.GetString("kind") {
	case "inventory":
		return 0
	case "stash":
		return 1
	case "loot":
		return 2
	default:
		return 3
	}
}

func storeLess(left, right *core.Record) bool {
	leftRank, rightRank := storeKindRank(left), storeKindRank(right)
	if leftRank != rightRank {
		return leftRank < rightRank
	}
	if leftRank == 1 {
		leftPersonal, rightPersonal := left.GetString("character") != "", right.GetString("character") != ""
		if leftPersonal != rightPersonal {
			return leftPersonal
		}
	}
	if left.GetString("name") != right.GetString("name") {
		return left.GetString("name") < right.GetString("name")
	}
	return left.Id < right.Id
}
