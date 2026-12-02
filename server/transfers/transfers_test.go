package transfers

import (
	"sync"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
	"olise/currency"
	_ "olise/migrations"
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
	t.Cleanup(func() {
		if err := app.ResetBootstrapState(); err != nil {
			t.Errorf("reset test app: %v", err)
		}
	})
	return app
}

func makeRecord(t *testing.T, app core.App, collection string, fields map[string]any) *core.Record {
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

func fixture(t *testing.T, app core.App, quantity int) (*core.Record, *core.Record, *core.Record) {
	t.Helper()
	system, err := app.FindFirstRecordByFilter("systems", "key = 'dnd5e'")
	if err != nil {
		t.Fatal(err)
	}
	game := makeRecord(t, app, "games", map[string]any{"name": "Test game", "system": system.Id})
	character := makeRecord(t, app, "characters", map[string]any{"name": "Test character", "game": game.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": game.Id, "kind": "inventory", "name": "Inventory", "character": character.Id})
	stash := makeRecord(t, app, "stores", map[string]any{"game": game.Id, "kind": "stash", "name": "Party"})
	item := makeRecord(t, app, "inventory_items", map[string]any{"store": inventory.Id, "name": "Rope", "quantity": quantity, "weight": 1, "weight_known": true})
	return item, inventory, stash
}

func TestItemPartialMovePreservesTotal(t *testing.T) {
	app := testApp(t)
	item, inventory, stash := fixture(t, app, 5)
	if err := Item(app, ItemRequest{ItemID: item.Id, Quantity: 2, Destination: Endpoint{Store: stash.Id}}); err != nil {
		t.Fatal(err)
	}
	remaining, err := app.FindRecordById("inventory_items", item.Id)
	if err != nil {
		t.Fatal(err)
	}
	moved, err := app.FindFirstRecordByFilter("inventory_items", "store = {:store}", map[string]any{"store": stash.Id})
	if err != nil {
		t.Fatal(err)
	}
	if remaining.GetInt("quantity") != 3 || moved.GetInt("quantity") != 2 || remaining.GetString("store") != inventory.Id {
		t.Fatalf("unexpected source/destination quantities: %d and %d", remaining.GetInt("quantity"), moved.GetInt("quantity"))
	}
}

func TestItemTransferToLoot(t *testing.T) {
	app := testApp(t)
	item, inventory, _ := fixture(t, app, 2)
	loot := makeRecord(t, app, "stores", map[string]any{"game": inventory.GetString("game"), "kind": "loot", "name": "Hidden cache"})
	if err := Item(app, ItemRequest{ItemID: item.Id, Quantity: 2, Destination: Endpoint{Store: loot.Id}}); err != nil {
		t.Fatal(err)
	}
	moved, err := app.FindRecordById("inventory_items", item.Id)
	if err != nil {
		t.Fatal(err)
	}
	if moved.GetString("store") != loot.Id {
		t.Fatalf("item stayed in %s instead of loot %s", moved.GetString("store"), loot.Id)
	}
}

func TestNestedContainerTransferKeepsContentsTogether(t *testing.T) {
	app := testApp(t)
	_, inventory, stash := fixture(t, app, 1)
	bag := makeRecord(t, app, "inventory_items", map[string]any{"store": inventory.Id, "name": "Bag", "quantity": 1, "is_container": true})
	box := makeRecord(t, app, "inventory_items", map[string]any{"store": inventory.Id, "container": bag.Id, "name": "Box", "quantity": 1, "is_container": true})
	coin := makeRecord(t, app, "inventory_items", map[string]any{"store": inventory.Id, "container": box.Id, "name": "Token", "quantity": 2})
	if err := Item(app, ItemRequest{ItemID: bag.Id, Quantity: 1, Destination: Endpoint{Store: stash.Id}}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{bag.Id, box.Id, coin.Id} {
		item, err := app.FindRecordById("inventory_items", id)
		if err != nil {
			t.Fatal(err)
		}
		if item.GetString("store") != stash.Id {
			t.Fatalf("item %s did not move to stash", id)
		}
	}
	movedCoin, err := app.FindRecordById("inventory_items", coin.Id)
	if err != nil {
		t.Fatal(err)
	}
	if movedCoin.GetString("container") != box.Id || movedCoin.GetInt("quantity") != 2 {
		t.Fatal("nested contents were changed")
	}
}

func TestConcurrentMovesCannotDuplicateItem(t *testing.T) {
	app := testApp(t)
	item, inventory, stash := fixture(t, app, 1)
	var wait sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			errs <- Item(app, ItemRequest{ItemID: item.Id, Quantity: 1, Destination: Endpoint{Store: stash.Id}})
		}()
	}
	wait.Wait()
	close(errs)
	successes := 0
	for err := range errs {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("expected exactly one successful transfer, got %d", successes)
	}
	items, err := app.FindRecordsByFilter("inventory_items", "store = {:inventory} || store = {:stash}", "", 0, 0, map[string]any{"inventory": inventory.Id, "stash": stash.Id})
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, entry := range items {
		total += entry.GetInt("quantity")
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("transfer duplicated or lost the item: %d total over %d stacks", total, len(items))
	}
}

func TestCoinTransferRejectsInsufficientBalanceWithoutMutation(t *testing.T) {
	app := testApp(t)
	_, inventory, stash := fixture(t, app, 1)
	inventory.Set("balances", map[string]int{"gp": 2})
	if err := app.Save(inventory); err != nil {
		t.Fatal(err)
	}
	err := Coins(app, CoinRequest{Source: Endpoint{Store: inventory.Id}, Destination: Endpoint{Store: stash.Id}, Denomination: "gp", Amount: 3})
	if err == nil {
		t.Fatal("expected insufficient balance error")
	}
	updated, err := app.FindRecordById("stores", inventory.Id)
	if err != nil {
		t.Fatal(err)
	}
	balances, err := currency.Decode(updated.Get("balances"))
	if err != nil {
		t.Fatal(err)
	}
	if balances["gp"] != 2 {
		t.Fatalf("failed transfer changed source balance: %d", balances["gp"])
	}
}

func TestTransfersRejectCrossGameDestination(t *testing.T) {
	app := testApp(t)
	item, _, _ := fixture(t, app, 4)
	system, err := app.FindFirstRecordByFilter("systems", "key = 'dnd5e'")
	if err != nil {
		t.Fatal(err)
	}
	otherGame := makeRecord(t, app, "games", map[string]any{"name": "Other game", "system": system.Id})
	otherStash := makeRecord(t, app, "stores", map[string]any{"game": otherGame.Id, "kind": "stash", "name": "Other party"})
	if err := Item(app, ItemRequest{ItemID: item.Id, Quantity: 2, Destination: Endpoint{Store: otherStash.Id}}); err == nil {
		t.Fatal("expected cross-game item transfer to fail")
	}
	unchanged, err := app.FindRecordById("inventory_items", item.Id)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.GetInt("quantity") != 4 {
		t.Fatalf("failed transfer changed item quantity: %d", unchanged.GetInt("quantity"))
	}
}

func TestCoinTransferMovesBalanceAtomically(t *testing.T) {
	app := testApp(t)
	_, inventory, stash := fixture(t, app, 1)
	inventory.Set("balances", map[string]int{"sp": 12})
	if err := app.Save(inventory); err != nil {
		t.Fatal(err)
	}
	if err := Coins(app, CoinRequest{Source: Endpoint{Store: inventory.Id}, Destination: Endpoint{Store: stash.Id}, Denomination: "sp", Amount: 7}); err != nil {
		t.Fatal(err)
	}
	updatedInventory, err := app.FindRecordById("stores", inventory.Id)
	if err != nil {
		t.Fatal(err)
	}
	updatedStash, err := app.FindRecordById("stores", stash.Id)
	if err != nil {
		t.Fatal(err)
	}
	from, err := currency.Decode(updatedInventory.Get("balances"))
	if err != nil {
		t.Fatal(err)
	}
	to, err := currency.Decode(updatedStash.Get("balances"))
	if err != nil {
		t.Fatal(err)
	}
	if from["sp"] != 5 || to["sp"] != 7 {
		t.Fatalf("unexpected coin balances: source %d, destination %d", from["sp"], to["sp"])
	}
}

func TestInventedCurrencyConcurrentTransfers(t *testing.T) {
	cleanup := currency.SetDenominationsForTest("invented", []string{"shell"})
	defer cleanup()
	app := testApp(t)
	system := makeRecord(t, app, "systems", map[string]any{"key": "invented", "name": "Invented"})
	game := makeRecord(t, app, "games", map[string]any{"name": "Test", "system": system.Id})
	character := makeRecord(t, app, "characters", map[string]any{"name": "Test", "game": game.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": game.Id, "kind": "inventory", "name": "Inventory", "character": character.Id, "balances": map[string]int{"shell": 10, "old": 8}})
	stash := makeRecord(t, app, "stores", map[string]any{"game": game.Id, "kind": "stash", "name": "Test"})
	var wait sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			results <- Coins(app, CoinRequest{Source: Endpoint{Store: inventory.Id}, Destination: Endpoint{Store: stash.Id}, Denomination: "shell", Amount: 7})
		}()
	}
	wait.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("expected one transfer, got %d", successes)
	}
	fromRecord, _ := app.FindRecordById("stores", inventory.Id)
	toRecord, _ := app.FindRecordById("stores", stash.Id)
	from, _ := currency.Decode(fromRecord.Get("balances"))
	to, _ := currency.Decode(toRecord.Get("balances"))
	if from["shell"] != 3 || to["shell"] != 7 || from["old"] != 8 {
		t.Fatalf("bad balances %v %v", from, to)
	}
	if err := Coins(app, CoinRequest{Source: Endpoint{Store: inventory.Id}, Destination: Endpoint{Store: stash.Id}, Denomination: "old", Amount: 1}); err == nil {
		t.Fatal("unsupported denomination transferred")
	}
}

func TestDeletingGameCascadesOwnedData(t *testing.T) {
	app := testApp(t)
	item, inventory, stash := fixture(t, app, 1)
	character, err := app.FindRecordById("characters", inventory.GetString("character"))
	if err != nil {
		t.Fatal(err)
	}
	game, err := app.FindRecordById("games", character.GetString("game"))
	if err != nil {
		t.Fatal(err)
	}
	book := makeRecord(t, app, "spellbooks", map[string]any{"character": character.Id, "name": "Book"})
	spell := makeRecord(t, app, "catalog", map[string]any{"system": game.GetString("system"), "type": "spell", "source": "TEST", "source_id": "spark", "name": "Spark", "original_json": map[string]any{"entries": []string{"A spark."}}})
	entry := makeRecord(t, app, "spellbook_spells", map[string]any{"spellbook": book.Id, "spell": spell.Id})
	personal := makeRecord(t, app, "stores", map[string]any{"game": game.Id, "kind": "stash", "name": "Personal", "character": character.Id})
	stashItem := makeRecord(t, app, "inventory_items", map[string]any{"store": stash.Id, "name": "Torch", "quantity": 1})
	if err := app.Delete(game); err != nil {
		t.Fatal(err)
	}
	for name, ids := range map[string][]string{
		"characters": {character.Id}, "stores": {inventory.Id, stash.Id, personal.Id},
		"inventory_items": {item.Id, stashItem.Id}, "spellbooks": {book.Id}, "spellbook_spells": {entry.Id},
	} {
		for _, id := range ids {
			if _, err := app.FindRecordById(name, id); err == nil {
				t.Errorf("%s %s survived game deletion", name, id)
			}
		}
	}
	if _, err := app.FindRecordById("catalog", spell.Id); err != nil {
		t.Fatal("catalog should survive game deletion:", err)
	}
}
