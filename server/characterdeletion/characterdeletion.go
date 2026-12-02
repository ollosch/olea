package characterdeletion

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"olise/currency"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

var (
	ErrInvalid                   = errors.New("invalid character deletion")
	ErrNotGM                     = errors.New("only the game master can delete characters")
	ErrBelongingsRequireDecision = errors.New("character has belongings; move them to Loot or explicitly discard them")
)

type PreviewRequest struct {
	Game      string `json:"game"`
	GM        string `json:"gm"`
	Character string `json:"character"`
}

type DeleteRequest struct {
	Game         string `json:"game"`
	GM           string `json:"gm"`
	Character    string `json:"character"`
	ExistingLoot string `json:"existingLoot"`
	CreateLoot   bool   `json:"createLoot"`
	LootName     string `json:"lootName"`
	LootLocation string `json:"lootLocation"`
	Discard      bool   `json:"discard"`
}

type Item struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Quantity    int    `json:"quantity"`
	Container   string `json:"container"`
	IsContainer bool   `json:"isContainer"`
}

type StoreGroup struct {
	ID        string           `json:"id"`
	Kind      string           `json:"kind"`
	Name      string           `json:"name"`
	Items     []Item           `json:"items"`
	ItemCount int              `json:"itemCount"`
	Quantity  int              `json:"quantity"`
	Balances  map[string]int64 `json:"balances"`
}

type PreviewResult struct {
	Game          string           `json:"game"`
	Character     string           `json:"character"`
	CharacterName string           `json:"characterName"`
	Stores        []StoreGroup     `json:"stores"`
	ItemCount     int              `json:"itemCount"`
	Quantity      int              `json:"quantity"`
	Balances      map[string]int64 `json:"balances"`
	HasBelongings bool             `json:"hasBelongings"`
}

type Result struct {
	Character     string           `json:"character"`
	DeletedStores []string         `json:"deletedStores"`
	MovedItems    int              `json:"movedItems"`
	MovedBalances map[string]int64 `json:"movedBalances,omitempty"`
	Loot          string           `json:"loot,omitempty"`
	CreatedLoot   bool             `json:"createdLoot,omitempty"`
	Discarded     bool             `json:"discarded,omitempty"`
}

type storeSnapshot struct {
	record   *core.Record
	items    []*core.Record
	balances map[string]int64
}

type snapshot struct {
	game      *core.Record
	character *core.Record
	stores    []storeSnapshot
}

func Preview(app core.App, request PreviewRequest) (PreviewResult, error) {
	if request.Game == "" || request.GM == "" || request.Character == "" {
		return PreviewResult{}, fmt.Errorf("%w: a game, game master, and character are required", ErrInvalid)
	}
	found, err := loadSnapshot(app, request.Game, request.GM, request.Character)
	if err != nil {
		return PreviewResult{}, err
	}
	preview := PreviewResult{
		Game:          request.Game,
		Character:     request.Character,
		CharacterName: found.character.GetString("name"),
		Balances:      map[string]int64{},
	}
	for _, store := range found.stores {
		group := StoreGroup{
			ID:       store.record.Id,
			Kind:     store.record.GetString("kind"),
			Name:     store.record.GetString("name"),
			Balances: store.balances,
			Items:    make([]Item, 0, len(store.items)),
		}
		for _, item := range store.items {
			entry := Item{
				ID:          item.Id,
				Name:        item.GetString("name"),
				Quantity:    item.GetInt("quantity"),
				Container:   item.GetString("container"),
				IsContainer: item.GetBool("is_container"),
			}
			group.Items = append(group.Items, entry)
			group.ItemCount++
			group.Quantity += entry.Quantity
		}
		preview.Stores = append(preview.Stores, group)
		preview.ItemCount += group.ItemCount
		preview.Quantity += group.Quantity
		for denomination, amount := range store.balances {
			preview.Balances[denomination] += amount
		}
	}
	preview.HasBelongings = found.hasBelongings()
	return preview, nil
}

func Delete(app core.App, request DeleteRequest) (Result, error) {
	if request.Game == "" || request.GM == "" || request.Character == "" {
		return Result{}, fmt.Errorf("%w: a game, game master, and character are required", ErrInvalid)
	}
	if request.Discard && (request.ExistingLoot != "" || request.CreateLoot) {
		return Result{}, fmt.Errorf("%w: discarding belongings cannot be combined with a Loot destination", ErrInvalid)
	}
	if request.ExistingLoot != "" && request.CreateLoot {
		return Result{}, fmt.Errorf("%w: choose either existing Loot or new Loot", ErrInvalid)
	}

	var result Result
	err := app.RunInTransaction(func(tx core.App) error {
		found, err := loadSnapshot(tx, request.Game, request.GM, request.Character)
		if err != nil {
			return err
		}
		hasBelongings := found.hasBelongings()
		if hasBelongings && !request.Discard && request.ExistingLoot == "" && !request.CreateLoot {
			return ErrBelongingsRequireDecision
		}

		var destination *core.Record
		createdLoot := false
		switch {
		case request.ExistingLoot != "":
			destination, err = loadLootDestination(tx, request.Game, request.ExistingLoot)
			if err != nil {
				return err
			}
		case request.CreateLoot && hasBelongings:
			destination, err = createHiddenLoot(tx, request.Game, found.character, request.LootName, request.LootLocation)
			if err != nil {
				return err
			}
			createdLoot = true
		}

		if destination != nil {
			if err := moveBelongings(tx, found, destination); err != nil {
				return err
			}
			result.Loot = destination.Id
			result.CreatedLoot = createdLoot
			result.MovedBalances = totalBalances(found)
			for _, store := range found.stores {
				result.MovedItems += len(store.items)
			}
		} else if request.Discard && hasBelongings {
			for _, store := range found.stores {
				for _, item := range store.items {
					if err := tx.Delete(item); err != nil {
						return err
					}
				}
			}
			result.Discarded = true
		}

		if err := clearSelections(tx, found.character.Id); err != nil {
			return err
		}
		for _, store := range found.stores {
			if err := tx.Delete(store.record); err != nil {
				return err
			}
			result.DeletedStores = append(result.DeletedStores, store.record.Id)
		}
		if err := tx.Delete(found.character); err != nil {
			return err
		}
		result.Character = found.character.Id
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func RegisterHooks(app core.App) {
	app.OnRecordDeleteRequest("characters").BindFunc(func(e *core.RecordRequestEvent) error {
		return e.BadRequestError("Characters must be deleted through the character deletion route so their belongings are preserved or explicitly discarded.", nil)
	})
}

func RegisterRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/olise/character-deletion/preview", func(re *core.RequestEvent) error {
		var request PreviewRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid character deletion request.", err)
		}
		preview, err := Preview(re.App, request)
		if err != nil {
			return deletionError(re, err)
		}
		return re.JSON(200, preview)
	})
	e.Router.POST("/api/olise/character-deletion/delete", func(re *core.RequestEvent) error {
		var request DeleteRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid character deletion request.", err)
		}
		result, err := Delete(re.App, request)
		if err != nil {
			return deletionError(re, err)
		}
		return re.JSON(200, result)
	})
}

func deletionError(re *core.RequestEvent, err error) error {
	if errors.Is(err, ErrNotGM) {
		return re.ForbiddenError(err.Error(), nil)
	}
	return re.BadRequestError(err.Error(), nil)
}

func loadSnapshot(app core.App, gameID, gmProfileID, characterID string) (*snapshot, error) {
	game, err := app.FindRecordById("games", gameID)
	if err != nil {
		return nil, fmt.Errorf("%w: game not found", ErrInvalid)
	}
	if game.GetString("gm_profile") != gmProfileID {
		return nil, ErrNotGM
	}
	character, err := app.FindRecordById("characters", characterID)
	if err != nil {
		return nil, fmt.Errorf("%w: character not found", ErrInvalid)
	}
	if character.GetString("game") != gameID {
		return nil, fmt.Errorf("%w: character belongs to another game", ErrInvalid)
	}

	records, err := app.FindRecordsByFilter(
		"stores",
		"game = {:game} && character = {:character}",
		"",
		0,
		0,
		dbx.Params{"game": gameID, "character": characterID},
	)
	if err != nil {
		return nil, err
	}
	found := &snapshot{game: game, character: character}
	for _, record := range records {
		switch record.GetString("kind") {
		case "inventory", "stash":
		default:
			continue
		}
		balances, err := currency.Decode(record.Get("balances"))
		if err != nil {
			return nil, fmt.Errorf("%w: store Currency is invalid", ErrInvalid)
		}
		items, err := app.FindRecordsByFilter(
			"inventory_items",
			"store = {:store}",
			"",
			0,
			0,
			dbx.Params{"store": record.Id},
		)
		if err != nil {
			return nil, err
		}
		found.stores = append(found.stores, storeSnapshot{record: record, items: items, balances: balances})
	}
	sort.SliceStable(found.stores, func(i, j int) bool {
		left, right := found.stores[i], found.stores[j]
		leftKind, rightKind := left.record.GetString("kind"), right.record.GetString("kind")
		if leftKind != rightKind {
			return leftKind == "inventory"
		}
		leftName, rightName := left.record.GetString("name"), right.record.GetString("name")
		if leftName != rightName {
			return leftName < rightName
		}
		return left.record.Id < right.record.Id
	})
	return found, nil
}

func (s *snapshot) hasBelongings() bool {
	for _, store := range s.stores {
		if len(store.items) > 0 {
			return true
		}
		for _, amount := range store.balances {
			if amount > 0 {
				return true
			}
		}
	}
	return false
}

func loadLootDestination(app core.App, gameID, lootID string) (*core.Record, error) {
	loot, err := app.FindRecordById("stores", lootID)
	if err != nil {
		return nil, fmt.Errorf("%w: Loot not found", ErrInvalid)
	}
	if loot.GetString("game") != gameID {
		return nil, fmt.Errorf("%w: Loot belongs to another game", ErrInvalid)
	}
	if loot.GetString("kind") != "loot" {
		return nil, fmt.Errorf("%w: destination must be Loot", ErrInvalid)
	}
	return loot, nil
}

func createHiddenLoot(app core.App, gameID string, character *core.Record, name, location string) (*core.Record, error) {
	collection, err := app.FindCollectionByNameOrId("stores")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		name = "Belongings of " + character.GetString("name")
	}
	loot := core.NewRecord(collection)
	loot.Set("game", gameID)
	loot.Set("kind", "loot")
	loot.Set("character", "")
	loot.Set("name", name)
	if location != "" && loot.Collection().Fields.GetByName("location") != nil {
		loot.Set("location", location)
	}
	loot.Set("visible", false)
	loot.Set("balances", map[string]int64{})
	if err := app.Save(loot); err != nil {
		return nil, err
	}
	return loot, nil
}

func moveBelongings(app core.App, found *snapshot, destination *core.Record) error {
	destinationBalances, err := currency.Decode(destination.Get("balances"))
	if err != nil {
		return fmt.Errorf("%w: destination Currency is invalid", ErrInvalid)
	}
	for _, store := range found.stores {
		for denomination, amount := range store.balances {
			next, err := currency.Add(destinationBalances[denomination], amount)
			if err != nil {
				return fmt.Errorf("%w: cannot preserve %s without losing Currency", ErrInvalid, denomination)
			}
			destinationBalances[denomination] = next
		}
	}
	for _, store := range found.stores {
		for _, item := range store.items {
			item.Set("store", destination.Id)
			if err := app.Save(item); err != nil {
				return err
			}
		}
	}
	destination.Set("balances", destinationBalances)
	return app.Save(destination)
}

func totalBalances(found *snapshot) map[string]int64 {
	totals := map[string]int64{}
	for _, store := range found.stores {
		for denomination, amount := range store.balances {
			totals[denomination] += amount
		}
	}
	return totals
}

func clearSelections(app core.App, characterID string) error {
	if _, err := app.FindCollectionByNameOrId("game_memberships"); err != nil {
		return nil
	}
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
		membership.Set("selected_character", "")
		if err := app.Save(membership); err != nil {
			return err
		}
	}
	return nil
}
