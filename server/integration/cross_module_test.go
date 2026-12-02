package integration

import (
	"errors"
	"testing"

	"olise/characterdeletion"
	"olise/currency"
	"olise/participation"
	"olise/playerview"
	"olise/stores"
	"olise/transfers"
)

func TestMoveCharacterToOtherGameMovesOwnedStoresAndClearsSelection(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	hero := character(t, f, "Hero", f.player)
	inv := inventoryFor(t, app, hero.Id)
	personal, err := createStash(t, app, f.game.Id, hero.Id, "Chest")
	if err != nil {
		t.Fatal(err)
	}
	party, err := createStash(t, app, f.game.Id, "", "Party")
	if err != nil {
		t.Fatal(err)
	}
	item := addItem(t, app, inv.Id, "", "Sword", 1, false)
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)

	hero.Set("game", f.otherGame.Id)
	if err := app.Save(hero); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{inv.Id, personal.Id} {
		store, err := app.FindRecordById("stores", id)
		if err != nil {
			t.Fatal(err)
		}
		if store.GetString("game") != f.otherGame.Id {
			t.Fatalf("owned store %s game = %q, want %q", id, store.GetString("game"), f.otherGame.Id)
		}
	}
	partyStore, err := app.FindRecordById("stores", party.Id)
	if err != nil {
		t.Fatal(err)
	}
	if partyStore.GetString("game") != f.game.Id {
		t.Fatal("party stash moved with the character")
	}
	movedItem, err := app.FindRecordById("inventory_items", item.Id)
	if err != nil {
		t.Fatal(err)
	}
	if movedItem.GetString("store") != inv.Id {
		t.Fatal("item did not stay with its inventory")
	}
	if got := membership(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != "" {
		t.Fatalf("old-game selection survived the move: %q", got)
	}

	view, err := playerview.PlayerView(app, f.otherGame.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	for _, store := range view.Stores {
		if store.ID == inv.Id {
			t.Fatal("inventory appeared in the new game before selection")
		}
	}
	if err := participation.SelectCharacter(app, f.otherGame.Id, f.player.Id, hero.Id); err != nil {
		t.Fatal(err)
	}
	view, err = playerview.PlayerView(app, f.otherGame.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, store := range view.Stores {
		if store.ID == inv.Id {
			found = true
		}
	}
	if !found {
		t.Fatal("inventory is missing after selecting the character in its new game")
	}
}

func TestDeleteClearsSelectionsAndRollsBackOnCurrencyOverflow(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	hero := character(t, f, "Hero", f.player)
	inv := inventoryFor(t, app, hero.Id)
	addItem(t, app, inv.Id, "", "Sword", 1, false)
	setBalances(t, app, inv.Id, map[string]int64{"old": currency.MaxBalance})
	loot, err := createLoot(t, app, f.game.Id, "Full")
	if err != nil {
		t.Fatal(err)
	}
	setBalances(t, app, loot.Id, map[string]int64{"old": 1})
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)

	_, err = characterdeletion.Delete(app, characterdeletion.DeleteRequest{
		Game: f.game.Id, GM: f.gm.Id, Character: hero.Id, ExistingLoot: loot.Id,
	})
	if !errors.Is(err, characterdeletion.ErrInvalid) {
		t.Fatalf("expected preservation overflow failure, got %v", err)
	}
	if _, err := app.FindRecordById("characters", hero.Id); err != nil {
		t.Fatal("character was deleted after failed preservation")
	}
	if got := membership(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != hero.Id {
		t.Fatalf("selection changed after failed preservation: %q", got)
	}
	if got := balancesOf(t, app, loot.Id)["old"]; got != 1 {
		t.Fatalf("destination Currency changed after failed preservation: %d", got)
	}
}

func TestPlayerCanMoveBelongingsToAndFromRevealedLoot(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	hero := character(t, f, "Hero", f.player)
	inv := inventoryFor(t, app, hero.Id)
	sword := addItem(t, app, inv.Id, "", "Sword", 1, false)
	loot, err := createLoot(t, app, f.game.Id, "Cache")
	if err != nil {
		t.Fatal(err)
	}
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)

	if err := playerview.TransferItem(app, playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
		ItemID: sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: loot.Id},
	}); err == nil {
		t.Fatal("player moved an item into hidden loot")
	}
	if _, err := stores.RevealLoot(app, loot.Id); err != nil {
		t.Fatal(err)
	}
	if err := playerview.TransferItem(app, playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
		ItemID: sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: loot.Id},
	}); err != nil {
		t.Fatal(err)
	}
	if err := playerview.TransferItem(app, playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
		ItemID: sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: inv.Id},
	}); err != nil {
		t.Fatal(err)
	}
	moved, err := app.FindRecordById("inventory_items", sword.Id)
	if err != nil {
		t.Fatal(err)
	}
	if moved.GetString("store") != inv.Id {
		t.Fatal("item did not return from revealed loot")
	}
}

func TestAssigningCharacterClearsPriorOwnerSelectionAndTransfers(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	hero := character(t, f, "Hero", f.player)
	inv := inventoryFor(t, app, hero.Id)
	party, err := createStash(t, app, f.game.Id, "", "Party")
	if err != nil {
		t.Fatal(err)
	}
	sword := addItem(t, app, inv.Id, "", "Sword", 1, false)
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)

	if err := participation.AssignCharacter(app, participation.AssignRequest{
		Game: f.game.Id, GM: f.gm.Id, Character: hero.Id, Profile: f.other.Id,
	}); err != nil {
		t.Fatal(err)
	}
	if got := membership(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != "" {
		t.Fatalf("prior owner remained selected: %q", got)
	}
	if err := playerview.TransferItem(app, playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
		ItemID: sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: party.Id},
	}); err == nil {
		t.Fatal("prior owner moved belongings after reassignment")
	}
	selectCharacter(t, app, f.game.Id, f.other.Id, hero.Id)
	if err := playerview.TransferItem(app, playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.other.Id, Role: playerview.RolePlayer,
		ItemID: sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: party.Id},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteCharacterWithZeroBalancesDoesNotCreateLoot(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	hero := character(t, f, "Hero", f.player)
	inv := inventoryFor(t, app, hero.Id)
	setBalances(t, app, inv.Id, map[string]int64{"gp": 0})
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)

	result, err := characterdeletion.Delete(app, characterdeletion.DeleteRequest{
		Game: f.game.Id, GM: f.gm.Id, Character: hero.Id,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Loot != "" || result.CreatedLoot {
		t.Fatalf("empty character created Loot: %+v", result)
	}
	if _, err := app.FindRecordById("characters", hero.Id); err == nil {
		t.Fatal("character was not deleted")
	}
}

func TestInventoryItemsRejectCrossGameStoreChangeWithAllHooks(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	hero := character(t, f, "Hero", f.player)
	inv := inventoryFor(t, app, hero.Id)
	foreign, err := createStash(t, app, f.otherGame.Id, "", "Foreign")
	if err != nil {
		t.Fatal(err)
	}
	item := addItem(t, app, inv.Id, "", "Sword", 1, false)

	item.Set("store", foreign.Id)
	if err := app.Save(item); err == nil {
		t.Fatal("cross-game item store change was accepted")
	}
}
