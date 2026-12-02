package stores

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/pocketbase/dbx"
	validation "github.com/pocketbase/ozzo-validation/v4"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/hook"
)

const (
	kindInventory = "inventory"
	kindStash     = "stash"
	kindLoot      = "loot"
)

var ErrNotLoot = errors.New("store is not loot")

func RegisterHooks(app core.App) {
	app.OnRecordCreate("stores").BindFunc(prepareStore)
	app.OnRecordValidate("stores").BindFunc(validateStore)
	app.OnRecordDeleteRequest("stores").BindFunc(protectInventoryDeletionRequest)
	app.OnRecordCreateExecute("characters").BindFunc(createCharacterInventory)
	app.OnRecordUpdateExecute("characters").Bind(&hook.Handler[*core.RecordEvent]{
		Id:       "oliseStoresMoveCharacterStores",
		Priority: -100,
		Func:     moveCharacterStores,
	})
	app.OnRecordUpdateExecute("games").BindFunc(protectGameSystemChange)
	app.OnRecordValidate("inventory_items").BindFunc(validateItem)
	app.OnRecordUpdateRequest("inventory_items").BindFunc(protectItemUpdateRequest)
}

func CreateStash(app core.App, gameID, characterID, name, location, notes string) (*core.Record, error) {
	if gameID == "" {
		return nil, fmt.Errorf("a game is required")
	}
	return saveStore(app, map[string]any{
		"game":      gameID,
		"kind":      kindStash,
		"character": characterID,
		"name":      name,
		"location":  location,
		"notes":     notes,
		"visible":   true,
	})
}

func CreateLoot(app core.App, gameID, name, location, notes string) (*core.Record, error) {
	if gameID == "" {
		return nil, fmt.Errorf("a game is required")
	}
	return saveStore(app, map[string]any{
		"game":     gameID,
		"kind":     kindLoot,
		"name":     name,
		"location": location,
		"notes":    notes,
		"visible":  false,
	})
}

func RevealLoot(app core.App, storeID string) (*core.Record, error) {
	if storeID == "" {
		return nil, fmt.Errorf("a loot store is required")
	}
	record, err := app.FindRecordById("stores", storeID)
	if err != nil {
		return nil, err
	}
	if record.GetString("kind") != kindLoot {
		return nil, ErrNotLoot
	}
	if record.GetBool("visible") {
		return record, nil
	}
	record.Set("visible", true)
	if err := app.Save(record); err != nil {
		return nil, err
	}
	return record, nil
}

func saveStore(app core.App, fields map[string]any) (*core.Record, error) {
	collection, err := app.FindCollectionByNameOrId("stores")
	if err != nil {
		return nil, err
	}
	record := core.NewRecord(collection)
	for key, value := range fields {
		record.Set(key, value)
	}
	if err := app.Save(record); err != nil {
		return nil, err
	}
	return record, nil
}

func prepareStore(e *core.RecordEvent) error {
	if e.Record.IsNew() {
		if e.Record.GetString("kind") == kindLoot {
			e.Record.Set("visible", false)
		} else {
			e.Record.Set("visible", true)
		}
	}
	return e.Next()
}

func validateStore(e *core.RecordEvent) error {
	record := e.Record
	kind := record.GetString("kind")
	gameID := record.GetString("game")
	characterID := record.GetString("character")

	if !record.IsNew() {
		persisted, err := e.App.FindRecordById("stores", record.Id)
		if err != nil {
			return err
		}
		if persisted.GetString("game") != gameID {
			return fieldError("game", "a store cannot change games")
		}
		if persisted.GetString("kind") != kind {
			return fieldError("kind", "a store cannot change kind")
		}
		if kind == kindInventory && persisted.GetString("character") != characterID {
			return fieldError("character", "an inventory cannot change characters")
		}
	}

	switch kind {
	case kindInventory:
		if characterID == "" {
			return fieldError("character", "an inventory requires a character")
		}
	case kindStash:
	case kindLoot:
		if characterID != "" {
			return fieldError("character", "loot cannot belong to a character")
		}
	default:
		return fieldError("kind", "choose inventory, stash, or loot")
	}

	if kind == kindInventory {
		if record.GetFloat("capacity") < 0 {
			return fieldError("capacity", "capacity cannot be negative")
		}
	} else if record.GetFloat("capacity") != 0 || record.GetBool("capacity_known") {
		return fieldError("capacity", "capacity is tracked only for inventories")
	}

	if characterID != "" {
		character, err := e.App.FindRecordById("characters", characterID)
		if err != nil {
			return fieldError("character", "character not found")
		}
		if character.GetString("game") != gameID {
			return fieldError("character", "character belongs to another game")
		}
	}

	if kind == kindInventory && characterID != "" {
		_, err := e.App.FindFirstRecordByFilter(
			"stores",
			"kind = 'inventory' && character = {:character} && id != {:id}",
			dbx.Params{"character": characterID, "id": record.Id},
		)
		if err == nil {
			return fieldError("character", "character already has an inventory")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}

	return e.Next()
}

func createCharacterInventory(e *core.RecordEvent) error {
	if err := e.Next(); err != nil {
		return err
	}
	character := e.Record
	gameID := character.GetString("game")
	if gameID == "" {
		return nil
	}
	_, err := e.App.FindFirstRecordByFilter(
		"stores",
		"kind = 'inventory' && character = {:character}",
		dbx.Params{"character": character.Id},
	)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	collection, err := e.App.FindCollectionByNameOrId("stores")
	if err != nil {
		return err
	}
	inventory := core.NewRecord(collection)
	inventory.Set("game", gameID)
	inventory.Set("kind", kindInventory)
	inventory.Set("character", character.Id)
	inventory.Set("name", "Inventory")
	inventory.Set("visible", true)
	return e.App.Save(inventory)
}

func moveCharacterStores(e *core.RecordEvent) error {
	persisted, err := e.App.FindRecordById("characters", e.Record.Id)
	if err != nil {
		return err
	}
	oldGameID := persisted.GetString("game")
	newGameID := e.Record.GetString("game")
	if oldGameID == "" || newGameID == "" || oldGameID == newGameID {
		return e.Next()
	}
	oldGame, err := e.App.FindRecordById("games", oldGameID)
	if err != nil {
		return err
	}
	newGame, err := e.App.FindRecordById("games", newGameID)
	if err != nil {
		return err
	}
	if oldGame.GetString("system") != newGame.GetString("system") {
		return fieldError("game", "a character cannot move between games with different systems")
	}
	if err := e.Next(); err != nil {
		return err
	}
	records, err := e.App.FindRecordsByFilter(
		"stores",
		"character = {:character}",
		"",
		0,
		0,
		dbx.Params{"character": e.Record.Id},
	)
	if err != nil {
		return err
	}
	for _, store := range records {
		store.Set("game", newGameID)
		if err := e.App.SaveNoValidate(store); err != nil {
			return err
		}
	}
	return nil
}

func protectInventoryDeletionRequest(e *core.RecordRequestEvent) error {
	if e.Record.GetString("kind") != kindInventory {
		return e.Next()
	}
	characterID := e.Record.GetString("character")
	if characterID == "" {
		return e.Next()
	}
	if _, err := e.App.FindRecordById("characters", characterID); err == nil {
		return e.BadRequestError("cannot remove an inventory while its character exists", nil)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return e.Next()
}

func protectGameSystemChange(e *core.RecordEvent) error {
	persisted, err := e.App.FindRecordById("games", e.Record.Id)
	if err != nil {
		return err
	}
	if persisted.GetString("system") == e.Record.GetString("system") {
		return e.Next()
	}
	hasCharacters, err := recordExists(e.App, "characters", "game = {:game}", dbx.Params{"game": e.Record.Id})
	if err != nil {
		return err
	}
	hasStores, err := recordExists(e.App, "stores", "game = {:game}", dbx.Params{"game": e.Record.Id})
	if err != nil {
		return err
	}
	if hasCharacters || hasStores {
		return fieldError("system", "a game with characters or stores cannot change systems")
	}
	return e.Next()
}

func protectItemUpdateRequest(e *core.RecordRequestEvent) error {
	persisted, err := e.App.FindRecordById("inventory_items", e.Record.Id)
	if err != nil {
		return err
	}
	oldStoreID := persisted.GetString("store")
	newStoreID := e.Record.GetString("store")
	hasChildren, err := recordExists(e.App, "inventory_items", "container = {:id}", dbx.Params{"id": e.Record.Id})
	if err != nil {
		return err
	}
	if newStoreID != oldStoreID {
		if hasChildren {
			return e.BadRequestError("Nested containers must be moved through the transfer route.", nil)
		}
		containerID := persisted.GetString("container")
		if containerID != "" {
			container, err := e.App.FindRecordById("inventory_items", containerID)
			if err != nil {
				return err
			}
			if container.GetString("store") != newStoreID {
				return e.BadRequestError("Nested items must be moved through the transfer route.", nil)
			}
		}
	}
	if e.Record.GetBool("is_container") != persisted.GetBool("is_container") && hasChildren {
		return e.BadRequestError("Cannot change an item with contents into or out of a container.", nil)
	}
	return e.Next()
}

func validateItem(e *core.RecordEvent) error {
	item := e.Record
	storeID := item.GetString("store")
	if storeID == "" {
		return fieldError("store", "an item must belong to a store")
	}
	store, err := e.App.FindRecordById("stores", storeID)
	if err != nil {
		return fieldError("store", "store not found")
	}
	game, err := e.App.FindRecordById("games", store.GetString("game"))
	if err != nil {
		return fieldError("store", "store game not found")
	}

	containerChanged := item.IsNew()
	if !item.IsNew() {
		persisted, err := e.App.FindRecordById("inventory_items", item.Id)
		if err != nil {
			return err
		}
		originalStoreID := persisted.GetString("store")
		containerChanged = persisted.GetString("container") != item.GetString("container")
		if originalStoreID != "" && originalStoreID != storeID {
			originalStore, err := e.App.FindRecordById("stores", originalStoreID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err == nil && originalStore.GetString("game") != store.GetString("game") {
				return fieldError("store", "items cannot move between games")
			}
		}
	}

	containerID := item.GetString("container")
	if containerID != "" {
		if containerID == item.Id {
			return fieldError("container", "an item cannot contain itself")
		}
		container, err := e.App.FindRecordById("inventory_items", containerID)
		if err != nil {
			return fieldError("container", "container not found")
		}
		if !container.GetBool("is_container") {
			return fieldError("container", "the chosen item is not a container")
		}
		if containerChanged && container.GetString("store") != storeID {
			return fieldError("container", "the container must be in the same store")
		}
		current := container
		seen := map[string]bool{}
		for current != nil {
			if current.Id == item.Id || seen[current.Id] {
				return fieldError("container", "containers cannot form a cycle")
			}
			seen[current.Id] = true
			parentID := current.GetString("container")
			if parentID == "" {
				break
			}
			if parentID == item.Id {
				return fieldError("container", "containers cannot form a cycle")
			}
			next, err := e.App.FindRecordById("inventory_items", parentID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					break
				}
				return err
			}
			current = next
		}
	}

	catalogID := item.GetString("catalog_item")
	if catalogID != "" {
		catalog, err := e.App.FindRecordById("catalog", catalogID)
		if err != nil {
			return fieldError("catalog_item", "catalog item not found")
		}
		if catalog.GetString("type") != "item" {
			return fieldError("catalog_item", "the catalog record is not an item")
		}
		if catalog.GetString("system") != game.GetString("system") {
			return fieldError("catalog_item", "the catalog item belongs to another system")
		}
	}

	return e.Next()
}

func recordExists(app core.App, collection, filter string, params dbx.Params) (bool, error) {
	_, err := app.FindFirstRecordByFilter(collection, filter, params)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return false, err
}

func fieldError(field, message string) error {
	return validation.Errors{field: errors.New(message)}
}
