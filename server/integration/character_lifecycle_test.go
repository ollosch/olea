package integration

import (
	"errors"
	"testing"

	"github.com/pocketbase/pocketbase/core"

	"olise/characterdeletion"
	"olise/participation"
)

func TestCharacterCreationAndSelectionWorkWithAllHooks(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)

	hero := character(t, f, "Hero", f.player)
	inventory := inventoryFor(t, app, hero.Id)
	if inventory.GetString("game") != f.game.Id || inventory.GetString("character") != hero.Id {
		t.Fatalf("automatic inventory has wrong ownership: game=%q character=%q", inventory.GetString("game"), inventory.GetString("character"))
	}
	if !inventory.GetBool("visible") || inventory.GetBool("capacity_known") {
		t.Fatalf("automatic inventory has wrong defaults: visible=%v capacityKnown=%v", inventory.GetBool("visible"), inventory.GetBool("capacity_known"))
	}

	sidekick := character(t, f, "Sidekick", f.player)
	sidekickInventory := inventoryFor(t, app, sidekick.Id)
	if sidekickInventory.Id == inventory.Id {
		t.Fatal("two characters share one automatic inventory")
	}

	if err := participation.SelectCharacter(app, f.game.Id, f.player.Id, hero.Id); err != nil {
		t.Fatal(err)
	}
	if got := membership(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != hero.Id {
		t.Fatalf("selected character = %q, want %q", got, hero.Id)
	}
}

func TestCharacterOwnerMustJoinBeforeCharacterCreation(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	outsider := makeRecord(t, app, "profiles", map[string]any{"name": "Outsider"})

	record := character(t, f, "Loose", nil)
	record.Set("owner", outsider.Id)
	if err := app.Save(record); err == nil {
		t.Fatal("a character owned by a non-member was accepted")
	}

	if err := participation.SelectCharacter(app, f.game.Id, outsider.Id, record.Id); !errors.Is(err, participation.ErrInvalid) {
		t.Fatalf("non-member selected a character: %v", err)
	}
}

func TestDeleteToLootPreservesNestedContentsAndCurrency(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)

	doomed := character(t, f, "Doomed", f.player)
	inventory := inventoryFor(t, app, doomed.Id)
	personal, err := createStash(t, app, f.game.Id, doomed.Id, "Chest")
	if err != nil {
		t.Fatal(err)
	}
	party, err := createStash(t, app, f.game.Id, "", "Party cart")
	if err != nil {
		t.Fatal(err)
	}
	loot, err := createLoot(t, app, f.game.Id, "Old cache")
	if err != nil {
		t.Fatal(err)
	}

	bag := addItem(t, app, inventory.Id, "", "Bag", 1, true)
	box := addItem(t, app, inventory.Id, bag.Id, "Box", 1, true)
	gem := addItem(t, app, inventory.Id, box.Id, "Gem", 3, false)
	torch := addItem(t, app, personal.Id, "", "Torch", 2, false)
	partyItem := addItem(t, app, party.Id, "", "Party rope", 1, false)

	setBalances(t, app, inventory.Id, map[string]int64{"gp": 2, "old": 1})
	setBalances(t, app, personal.Id, map[string]int64{"sp": 3, "old": 2})
	setBalances(t, app, loot.Id, map[string]int64{"gp": 5, "pp": 1, "old": 4})
	selectCharacter(t, app, f.game.Id, f.player.Id, doomed.Id)

	preview, err := characterdeletion.Preview(app, characterdeletion.PreviewRequest{Game: f.game.Id, GM: f.gm.Id, Character: doomed.Id})
	if err != nil {
		t.Fatal(err)
	}
	if !preview.HasBelongings || preview.ItemCount != 4 || preview.Quantity != 7 {
		t.Fatalf("unexpected preview totals: %+v", preview)
	}
	if preview.Balances["gp"] != 2 || preview.Balances["sp"] != 3 || preview.Balances["old"] != 3 {
		t.Fatalf("unexpected preview balances: %#v", preview.Balances)
	}

	result, err := characterdeletion.Delete(app, characterdeletion.DeleteRequest{
		Game: f.game.Id, GM: f.gm.Id, Character: doomed.Id, ExistingLoot: loot.Id,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Loot != loot.Id || result.CreatedLoot || result.MovedItems != 4 || result.MovedBalances["old"] != 3 {
		t.Fatalf("unexpected deletion result: %+v", result)
	}
	if len(result.DeletedStores) != 2 {
		t.Fatalf("deleted stores = %d, want 2", len(result.DeletedStores))
	}

	for _, original := range []struct {
		record *core.Record
		parent string
	}{{bag, ""}, {box, bag.Id}, {gem, box.Id}, {torch, ""}} {
		moved, err := app.FindRecordById("inventory_items", original.record.Id)
		if err != nil {
			t.Fatalf("item %s was lost: %v", original.record.GetString("name"), err)
		}
		if moved.GetString("store") != loot.Id {
			t.Fatalf("item %s moved to %q, want loot", moved.GetString("name"), moved.GetString("store"))
		}
		if moved.GetString("container") != original.parent {
			t.Fatalf("item %s container = %q, want %q", moved.GetString("name"), moved.GetString("container"), original.parent)
		}
		if moved.GetInt("quantity") != original.record.GetInt("quantity") {
			t.Fatalf("item %s quantity = %d, want %d", moved.GetString("name"), moved.GetInt("quantity"), original.record.GetInt("quantity"))
		}
	}

	balances := balancesOf(t, app, loot.Id)
	if balances["gp"] != 7 || balances["sp"] != 3 || balances["pp"] != 1 || balances["old"] != 7 {
		t.Fatalf("unexpected loot balances after preservation: %#v", balances)
	}

	mustNotExist(t, app, "characters", doomed.Id)
	mustNotExist(t, app, "stores", inventory.Id)
	mustNotExist(t, app, "stores", personal.Id)
	if _, err := app.FindRecordById("stores", party.Id); err != nil {
		t.Fatalf("party stash did not survive: %v", err)
	}
	if _, err := app.FindRecordById("inventory_items", partyItem.Id); err != nil {
		t.Fatalf("party item did not survive: %v", err)
	}
	if got := membership(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != "" {
		t.Fatalf("selection survived deletion: %q", got)
	}
}

func TestDeleteCreatesHiddenLootAndKeepsPartyStash(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)

	doomed := character(t, f, "Lost", f.player)
	inventory := inventoryFor(t, app, doomed.Id)
	party, err := createStash(t, app, f.game.Id, "", "Party")
	if err != nil {
		t.Fatal(err)
	}
	bag := addItem(t, app, inventory.Id, "", "Bag", 1, true)
	gem := addItem(t, app, inventory.Id, bag.Id, "Gem", 2, false)
	partyItem := addItem(t, app, party.Id, "", "Shared torch", 1, false)
	setBalances(t, app, inventory.Id, map[string]int64{"gp": 4, "old": 1})
	selectCharacter(t, app, f.game.Id, f.player.Id, doomed.Id)

	result, err := characterdeletion.Delete(app, characterdeletion.DeleteRequest{
		Game: f.game.Id, GM: f.gm.Id, Character: doomed.Id, CreateLoot: true, LootName: "Hoard", LootLocation: "Cave",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.CreatedLoot || result.Loot == "" || result.MovedItems != 2 {
		t.Fatalf("unexpected new loot result: %+v", result)
	}
	loot, err := app.FindRecordById("stores", result.Loot)
	if err != nil {
		t.Fatal(err)
	}
	if loot.GetString("kind") != "loot" || loot.GetBool("visible") {
		t.Fatalf("new loot kind/visibility = %q/%v", loot.GetString("kind"), loot.GetBool("visible"))
	}
	if loot.GetString("name") != "Hoard" || loot.GetString("location") != "Cave" {
		t.Fatalf("new loot name/location = %q/%q", loot.GetString("name"), loot.GetString("location"))
	}
	if balances := balancesOf(t, app, loot.Id); balances["gp"] != 4 || balances["old"] != 1 {
		t.Fatalf("new loot balances = %#v", balances)
	}
	for _, item := range []*core.Record{bag, gem} {
		moved, err := app.FindRecordById("inventory_items", item.Id)
		if err != nil {
			t.Fatalf("item %s was lost: %v", item.GetString("name"), err)
		}
		if moved.GetString("store") != loot.Id {
			t.Fatalf("item %s not moved to new loot", item.GetString("name"))
		}
	}
	if moved, err := app.FindRecordById("inventory_items", gem.Id); err != nil || moved.GetString("container") != bag.Id {
		t.Fatalf("nested relationship was not preserved: %v", err)
	}
	if _, err := app.FindRecordById("stores", party.Id); err != nil {
		t.Fatal("party stash did not survive")
	}
	if _, err := app.FindRecordById("inventory_items", partyItem.Id); err != nil {
		t.Fatal("party item did not survive")
	}
	if got := membership(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != "" {
		t.Fatalf("selection survived deletion: %q", got)
	}
}

func TestDeleteWithoutBelongingsRemovesOnlyPersonalStores(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)

	empty := character(t, f, "Empty", f.player)
	inventory := inventoryFor(t, app, empty.Id)
	personal, err := createStash(t, app, f.game.Id, empty.Id, "Chest")
	if err != nil {
		t.Fatal(err)
	}
	party, err := createStash(t, app, f.game.Id, "", "Party")
	if err != nil {
		t.Fatal(err)
	}
	partyItem := addItem(t, app, party.Id, "", "Shared", 1, false)
	selectCharacter(t, app, f.game.Id, f.player.Id, empty.Id)

	result, err := characterdeletion.Delete(app, characterdeletion.DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: empty.Id})
	if err != nil {
		t.Fatal(err)
	}
	if result.Loot != "" || result.CreatedLoot || result.Discarded || len(result.DeletedStores) != 2 {
		t.Fatalf("unexpected empty deletion result: %+v", result)
	}
	for _, id := range []string{inventory.Id, personal.Id} {
		mustNotExist(t, app, "stores", id)
	}
	if _, err := app.FindRecordById("stores", party.Id); err != nil {
		t.Fatal("party stash did not survive")
	}
	if _, err := app.FindRecordById("inventory_items", partyItem.Id); err != nil {
		t.Fatal("party item did not survive")
	}
	if got := membership(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != "" {
		t.Fatalf("selection survived deletion: %q", got)
	}
}
