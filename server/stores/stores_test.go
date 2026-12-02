package stores

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	_ "olise/migrations"
	"olise/transfers"
)

func testApp(t *testing.T) core.App {
	t.Helper()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := app.RunAppMigrations(); err != nil {
		t.Fatal(err)
	}
	RegisterHooks(app)
	t.Cleanup(func() {
		if err := app.ResetBootstrapState(); err != nil {
			t.Errorf("reset test app: %v", err)
		}
	})
	return app
}

func saveRecord(t *testing.T, app core.App, collection string, fields map[string]any) *core.Record {
	t.Helper()
	model, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		t.Fatal(err)
	}
	record := core.NewRecord(model)
	for key, value := range fields {
		record.Set(key, value)
	}
	if err := app.Save(record); err != nil {
		t.Fatalf("save %s: %v", collection, err)
	}
	return record
}

func trySaveRecord(t *testing.T, app core.App, collection string, fields map[string]any) error {
	t.Helper()
	model, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		t.Fatal(err)
	}
	record := core.NewRecord(model)
	for key, value := range fields {
		record.Set(key, value)
	}
	return app.Save(record)
}

type fixture struct {
	system    *core.Record
	other     *core.Record
	game      *core.Record
	otherGame *core.Record
	character *core.Record
	inventory *core.Record
}

func newFixture(t *testing.T, app core.App) fixture {
	t.Helper()
	system, err := app.FindFirstRecordByFilter("systems", "key = 'dnd5e'")
	if err != nil {
		t.Fatal(err)
	}
	otherSystem, err := app.FindFirstRecordByFilter("systems", "key = 'adnd2e'")
	if err != nil {
		t.Fatal(err)
	}
	game := saveRecord(t, app, "games", map[string]any{"name": "Game", "system": system.Id})
	otherGame := saveRecord(t, app, "games", map[string]any{"name": "Other game", "system": otherSystem.Id})
	character := saveRecord(t, app, "characters", map[string]any{"name": "Hero", "game": game.Id})
	inventory, err := app.FindFirstRecordByFilter("stores", "kind = 'inventory' && character = {:character}", map[string]any{"character": character.Id})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{
		system:    system,
		other:     otherSystem,
		game:      game,
		otherGame: otherGame,
		character: character,
		inventory: inventory,
	}
}

func storesFor(t *testing.T, app core.App, filter string, params map[string]any) []*core.Record {
	t.Helper()
	records, err := app.FindRecordsByFilter("stores", filter, "", 0, 0, params)
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func TestCharacterAutomaticallyReceivesExactlyOneInventory(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	inventories := storesFor(t, app, "kind = 'inventory' && character = {:character}", map[string]any{"character": f.character.Id})
	if len(inventories) != 1 {
		t.Fatalf("expected exactly one inventory, got %d", len(inventories))
	}
	inventory := inventories[0]
	if inventory.GetString("game") != f.game.Id || inventory.GetString("character") != f.character.Id {
		t.Fatalf("inventory has wrong game or character: %s / %s", inventory.GetString("game"), inventory.GetString("character"))
	}
	if inventory.GetBool("capacity_known") {
		t.Fatal("new inventory should start with unknown capacity")
	}
	if inventory.GetBool("visible") != true {
		t.Fatal("inventory should be visible")
	}

	second := saveRecord(t, app, "characters", map[string]any{"name": "Second", "game": f.game.Id})
	secondInventories := storesFor(t, app, "kind = 'inventory' && character = {:character}", map[string]any{"character": second.Id})
	if len(secondInventories) != 1 {
		t.Fatalf("second character should receive one inventory, got %d", len(secondInventories))
	}
	if secondInventories[0].Id == inventory.Id {
		t.Fatal("characters share an inventory")
	}
}

func TestDuplicateAndOrphanInventoriesAreRejected(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	if err := trySaveRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "name": "Duplicate", "character": f.character.Id}); err == nil {
		t.Fatal("accepted a second inventory for the same character")
	}
	if err := trySaveRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "name": "Orphan"}); err == nil {
		t.Fatal("accepted an inventory without a character")
	}
	otherCharacter := saveRecord(t, app, "characters", map[string]any{"name": "Foreign", "game": f.otherGame.Id})
	if err := trySaveRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "name": "Cross game", "character": otherCharacter.Id}); err == nil {
		t.Fatal("accepted an inventory whose character belongs to another game")
	}
	if err := trySaveRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "loot", "name": "Loot", "character": f.character.Id}); err == nil {
		t.Fatal("accepted loot owned by a character")
	}
}

func TestCharacterAndInventoryCreationRollBackTogether(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	before := storesFor(t, app, "kind = 'inventory'", nil)
	app.OnRecordCreate("stores").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("kind") == "inventory" {
			return errors.New("forced inventory failure")
		}
		return e.Next()
	})
	model, err := app.FindCollectionByNameOrId("characters")
	if err != nil {
		t.Fatal(err)
	}
	character := core.NewRecord(model)
	character.Set("name", "Rollback")
	character.Set("game", f.game.Id)
	err = app.Save(character)
	if err == nil {
		t.Fatal("expected character creation to fail when inventory creation fails")
	}
	if _, err := app.FindFirstRecordByFilter("characters", "name = 'Rollback'"); err == nil {
		t.Fatal("failed transaction left the character behind")
	}
	after := storesFor(t, app, "kind = 'inventory'", nil)
	if len(after) != len(before) {
		t.Fatal("failed transaction left an orphan inventory behind")
	}
}

func TestCharacterRequestRollsBackWhenInventoryCreationFails(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	app.OnRecordCreate("stores").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("kind") == "inventory" {
			return errors.New("forced inventory failure")
		}
		return e.Next()
	})
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	body, err := json.Marshal(map[string]any{"name": "ApiRollback", "game": f.game.Id})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, server.URL+"/api/collections/characters/records", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("character request status = %d, want %d", response.StatusCode, http.StatusBadRequest)
	}
	if _, err := app.FindFirstRecordByFilter("characters", "name = 'ApiRollback'"); err == nil {
		t.Fatal("failed request left the character behind")
	}
}

func TestStoreOwnershipGameKindAndCapacityRules(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	stash, err := CreateStash(app, f.game.Id, f.character.Id, "Inn chest", "The inn", "Rented room")
	if err != nil {
		t.Fatal(err)
	}
	party, err := CreateStash(app, f.game.Id, "", "Party bag", "", "")
	if err != nil {
		t.Fatal(err)
	}
	otherParty, err := CreateStash(app, f.game.Id, "", "Second party bag", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if stash.GetString("game") != f.game.Id || stash.GetString("character") != f.character.Id || stash.GetString("location") != "The inn" {
		t.Fatal("personal stash did not preserve ownership and location")
	}
	if party.GetString("character") != "" || otherParty.GetString("character") != "" {
		t.Fatal("party stash should not have an owner")
	}
	if party.Id == otherParty.Id {
		t.Fatal("party stashes should not be deduplicated")
	}
	otherCharacter := saveRecord(t, app, "characters", map[string]any{"name": "Foreign", "game": f.otherGame.Id})
	if _, err := CreateStash(app, f.game.Id, otherCharacter.Id, "Wrong game", "", ""); err == nil {
		t.Fatal("accepted a stash owned by a character from another game")
	}

	if err := trySaveRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "name": "Capacity stash", "capacity": 10, "capacity_known": true}); err == nil {
		t.Fatal("accepted carrying capacity on a stash")
	}
	if err := trySaveRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "name": "Capacity inventory", "character": f.character.Id, "capacity": 10, "capacity_known": true}); err == nil {
		t.Fatal("accepted a duplicate inventory while checking capacity")
	}
	inventory := f.inventory
	inventory.Set("capacity", 12)
	inventory.Set("capacity_known", true)
	if err := app.Save(inventory); err != nil {
		t.Fatalf("inventory capacity should be editable: %v", err)
	}

	party.Set("kind", "loot")
	if err := app.Save(party); err == nil {
		t.Fatal("store kind was allowed to change")
	}
	persisted, err := app.FindRecordById("stores", party.Id)
	if err != nil {
		t.Fatal(err)
	}
	persisted.Set("game", f.otherGame.Id)
	if err := app.Save(persisted); err == nil {
		t.Fatal("store game was allowed to change")
	}
}

func TestInventoryCannotBeDeletedDirectlyWhileItsCharacterExists(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	request, err := http.NewRequest(http.MethodDelete, server.URL+"/api/collections/stores/records/"+f.inventory.Id, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("direct inventory delete status = %d, want %d", response.StatusCode, http.StatusBadRequest)
	}
	if _, err := app.FindRecordById("stores", f.inventory.Id); err != nil {
		t.Fatal("rejected deletion removed the inventory:", err)
	}
	if err := app.Delete(f.character); err != nil {
		t.Fatal(err)
	}
	if _, err := app.FindRecordById("stores", f.inventory.Id); err == nil {
		t.Fatal("character cascade did not remove the inventory")
	}
}

func TestLootStartsHiddenAndRevealMakesItVisible(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	loot, err := CreateLoot(app, f.game.Id, "Dragon hoard", "Cave", "Behind the statue")
	if err != nil {
		t.Fatal(err)
	}
	if loot.GetString("kind") != "loot" || loot.GetString("game") != f.game.Id || loot.GetString("location") != "Cave" {
		t.Fatal("loot did not preserve its game and reminder location")
	}
	if loot.GetBool("visible") {
		t.Fatal("new loot should start hidden")
	}
	direct := saveRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "loot", "name": "Claimed visible", "visible": true})
	if direct.GetBool("visible") {
		t.Fatal("loot created visible instead of hidden")
	}
	if _, err := app.FindRecordById("stores", loot.Id); err != nil {
		t.Fatal(err)
	}

	item := saveRecord(t, app, "inventory_items", map[string]any{"store": loot.Id, "name": "Crown", "quantity": 1})
	loot.Set("balances", map[string]int{"gp": 50})
	if err := app.Save(loot); err != nil {
		t.Fatal(err)
	}
	revealed, err := RevealLoot(app, loot.Id)
	if err != nil {
		t.Fatal(err)
	}
	if !revealed.GetBool("visible") {
		t.Fatal("revealed loot is still hidden")
	}
	if _, err := app.FindRecordById("inventory_items", item.Id); err != nil {
		t.Fatal("revealing loot changed its items:", err)
	}
	again, err := RevealLoot(app, loot.Id)
	if err != nil {
		t.Fatal(err)
	}
	if !again.GetBool("visible") {
		t.Fatal("revealing loot twice hid it")
	}
	if _, err := RevealLoot(app, f.inventory.Id); !errors.Is(err, ErrNotLoot) {
		t.Fatalf("expected ErrNotLoot for an inventory, got %v", err)
	}
	otherLoot, err := CreateLoot(app, f.otherGame.Id, "Other hoard", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if otherLoot.GetBool("visible") {
		t.Fatal("loot in another game was revealed")
	}
}

func TestStashesHoldItemsAndCurrencyThroughTransfers(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	personal, err := CreateStash(app, f.game.Id, f.character.Id, "Home", "Village", "")
	if err != nil {
		t.Fatal(err)
	}
	party, err := CreateStash(app, f.game.Id, "", "Party cart", "Road", "")
	if err != nil {
		t.Fatal(err)
	}
	item := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "name": "Rope", "quantity": 4})
	f.inventory.Set("balances", map[string]int{"gp": 10})
	if err := app.Save(f.inventory); err != nil {
		t.Fatal(err)
	}
	if err := transfers.Item(app, transfers.ItemRequest{ItemID: item.Id, Quantity: 3, Destination: transfers.Endpoint{Store: personal.Id}}); err != nil {
		t.Fatal(err)
	}
	if err := transfers.Coins(app, transfers.CoinRequest{Source: transfers.Endpoint{Store: f.inventory.Id}, Destination: transfers.Endpoint{Store: party.Id}, Denomination: "gp", Amount: 4}); err != nil {
		t.Fatal(err)
	}
	remaining, err := app.FindRecordById("inventory_items", item.Id)
	if err != nil {
		t.Fatal(err)
	}
	moved, err := app.FindFirstRecordByFilter("inventory_items", "store = {:store}", map[string]any{"store": personal.Id})
	if err != nil {
		t.Fatal(err)
	}
	if remaining.GetInt("quantity") != 1 || moved.GetInt("quantity") != 3 {
		t.Fatalf("unexpected quantities after stash transfer: %d / %d", remaining.GetInt("quantity"), moved.GetInt("quantity"))
	}
	partyBalance, err := app.FindRecordById("stores", party.Id)
	if err != nil {
		t.Fatal(err)
	}
	balances, err := balanceMap(partyBalance)
	if err != nil {
		t.Fatal(err)
	}
	if balances["gp"] != 4 {
		t.Fatalf("party stash balance = %d, want 4", balances["gp"])
	}
}

func TestInventoryItemStoreContainerAndCatalogRules(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	stash, err := CreateStash(app, f.game.Id, "", "Party", "", "")
	if err != nil {
		t.Fatal(err)
	}
	otherStash, err := CreateStash(app, f.otherGame.Id, "", "Foreign", "", "")
	if err != nil {
		t.Fatal(err)
	}
	otherGameItem := saveRecord(t, app, "inventory_items", map[string]any{"store": otherStash.Id, "name": "Foreign rope", "quantity": 1})

	if err := trySaveRecord(t, app, "inventory_items", map[string]any{"name": "No store", "quantity": 1}); err == nil {
		t.Fatal("accepted an item without a store")
	}
	bag := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "name": "Bag", "quantity": 1, "is_container": true})
	box := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "container": bag.Id, "name": "Box", "quantity": 1, "is_container": true})
	if box.GetString("container") != bag.Id {
		t.Fatal("container relationship was not persisted")
	}
	if err := trySaveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "container": box.Id, "name": "Token", "quantity": 1}); err != nil {
		t.Fatal(err)
	}
	notContainer := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "name": "Rope", "quantity": 1})
	if err := trySaveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "container": notContainer.Id, "name": "Invalid", "quantity": 1}); err == nil {
		t.Fatal("accepted a non-container as a container")
	}
	if err := trySaveRecord(t, app, "inventory_items", map[string]any{"store": stash.Id, "container": bag.Id, "name": "Wrong store", "quantity": 1}); err == nil {
		t.Fatal("accepted a container from another store")
	}
	otherGameItem.Set("store", stash.Id)
	if err := app.Save(otherGameItem); err == nil {
		t.Fatal("moved an item across games")
	}
	bag.Set("container", box.Id)
	if err := app.Save(bag); err == nil {
		t.Fatal("accepted a container cycle")
	}
	bag.Set("container", bag.Id)
	if err := app.Save(bag); err == nil {
		t.Fatal("accepted an item as its own container")
	}
	bag.Set("container", "")
	if err := app.Save(bag); err != nil {
		t.Fatal(err)
	}

	catalogItem := saveRecord(t, app, "catalog", map[string]any{"system": f.system.Id, "type": "item", "source": "TEST", "source_id": "rope", "name": "Rope", "original_json": map[string]any{"name": "test"}})
	foreignCatalogItem := saveRecord(t, app, "catalog", map[string]any{"system": f.other.Id, "type": "item", "source": "TEST", "source_id": "rope", "name": "Rope", "original_json": map[string]any{"name": "test"}})
	spell := saveRecord(t, app, "catalog", map[string]any{"system": f.system.Id, "type": "spell", "source": "TEST", "source_id": "spark", "name": "Spark", "original_json": map[string]any{"name": "test"}})
	linked := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "name": "Catalog rope", "quantity": 1, "catalog_item": catalogItem.Id})
	if linked.GetString("catalog_item") != catalogItem.Id {
		t.Fatal("catalog link was not persisted")
	}
	if err := trySaveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "name": "Foreign catalog", "quantity": 1, "catalog_item": foreignCatalogItem.Id}); err == nil {
		t.Fatal("accepted a catalog item from another system")
	}
	if err := trySaveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "name": "Spell link", "quantity": 1, "catalog_item": spell.Id}); err == nil {
		t.Fatal("accepted a non-item catalog record")
	}
}

func TestContainerTransferKeepsNestingWithHooksRegistered(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	stash, err := CreateStash(app, f.game.Id, "", "Party", "", "")
	if err != nil {
		t.Fatal(err)
	}
	bag := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "name": "Bag", "quantity": 1, "is_container": true})
	box := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "container": bag.Id, "name": "Box", "quantity": 1, "is_container": true})
	token := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "container": box.Id, "name": "Token", "quantity": 2})
	if err := transfers.Item(app, transfers.ItemRequest{ItemID: bag.Id, Quantity: 1, Destination: transfers.Endpoint{Store: stash.Id}}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{bag.Id, box.Id, token.Id} {
		item, err := app.FindRecordById("inventory_items", id)
		if err != nil {
			t.Fatal(err)
		}
		if item.GetString("store") != stash.Id {
			t.Fatalf("nested item %s did not reach the stash", id)
		}
	}
	movedToken, err := app.FindRecordById("inventory_items", token.Id)
	if err != nil {
		t.Fatal(err)
	}
	if movedToken.GetString("container") != box.Id || movedToken.GetInt("quantity") != 2 {
		t.Fatal("nested contents changed during transfer")
	}
}

func TestInternalBulkMoveAndCharacterDeletionStayValid(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	stash, err := CreateStash(app, f.game.Id, f.character.Id, "Chest", "", "")
	if err != nil {
		t.Fatal(err)
	}
	loot, err := CreateLoot(app, f.game.Id, "Belongings", "", "")
	if err != nil {
		t.Fatal(err)
	}
	bag := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "name": "Bag", "quantity": 1, "is_container": true})
	box := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "container": bag.Id, "name": "Box", "quantity": 1, "is_container": true})
	token := saveRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "container": box.Id, "name": "Token", "quantity": 1})
	torch := saveRecord(t, app, "inventory_items", map[string]any{"store": stash.Id, "name": "Torch", "quantity": 2})
	if err := app.RunInTransaction(func(tx core.App) error {
		for _, id := range []string{token.Id, box.Id, bag.Id, torch.Id} {
			item, err := tx.FindRecordById("inventory_items", id)
			if err != nil {
				return err
			}
			item.Set("store", loot.Id)
			if err := tx.Save(item); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("child-first bulk move failed: %v", err)
	}
	if err := app.RunInTransaction(func(tx core.App) error {
		for _, id := range []string{f.inventory.Id, stash.Id} {
			store, err := tx.FindRecordById("stores", id)
			if err != nil {
				return err
			}
			if err := tx.Delete(store); err != nil {
				return err
			}
		}
		character, err := tx.FindRecordById("characters", f.character.Id)
		if err != nil {
			return err
		}
		return tx.Delete(character)
	}); err != nil {
		t.Fatalf("internal store then character deletion failed: %v", err)
	}
	if _, err := app.FindRecordById("characters", f.character.Id); err == nil {
		t.Fatal("character was not deleted")
	}
	if _, err := app.FindRecordById("stores", loot.Id); err != nil {
		t.Fatal("destination loot was removed with the character:", err)
	}
}

func TestCharacterGameIsImmutable(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	sameSystemGame := saveRecord(t, app, "games", map[string]any{"name": "Same system", "system": f.system.Id})

	for name, gameID := range map[string]string{"same system": sameSystemGame.Id, "different system": f.otherGame.Id} {
		character, err := app.FindRecordById("characters", f.character.Id)
		if err != nil {
			t.Fatal(err)
		}
		character.Set("game", gameID)
		if err := app.Save(character); err == nil {
			t.Fatalf("character moved to a %s game", name)
		}
	}
	stored, err := app.FindRecordById("characters", f.character.Id)
	if err != nil {
		t.Fatal(err)
	}
	if stored.GetString("game") != f.game.Id {
		t.Fatalf("rejected game change moved the character to %q", stored.GetString("game"))
	}
	inventory, err := app.FindRecordById("stores", f.inventory.Id)
	if err != nil {
		t.Fatal(err)
	}
	if inventory.GetString("game") != f.game.Id {
		t.Fatal("rejected game change moved the inventory")
	}
}

func TestGameSystemChangeIsBlockedWhileGameHasCharactersOrStores(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	game, err := app.FindRecordById("games", f.game.Id)
	if err != nil {
		t.Fatal(err)
	}
	game.Set("system", f.other.Id)
	if err := app.Save(game); err == nil {
		t.Fatal("game with a character and inventory changed systems")
	}
	empty := saveRecord(t, app, "games", map[string]any{"name": "Empty", "system": f.system.Id})
	empty.Set("system", f.other.Id)
	if err := app.Save(empty); err != nil {
		t.Fatalf("empty game should be able to change systems: %v", err)
	}
}

func balanceMap(record *core.Record) (map[string]int64, error) {
	result := map[string]int64{}
	if err := record.UnmarshalJSONField("balances", &result); err != nil {
		return nil, err
	}
	return result, nil
}
