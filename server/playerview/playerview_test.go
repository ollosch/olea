package playerview

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/subscriptions"

	"olise/currency"
	_ "olise/migrations"
	"olise/participation"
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

type fixture struct {
	app       core.App
	system    *core.Record
	gm        *core.Record
	player    *core.Record
	other     *core.Record
	game      *core.Record
	otherGame *core.Record

	selected   *core.Record
	second     *core.Record
	otherPC    *core.Record
	foreignPC  *core.Record
	unowned    *core.Record
	inventory  *core.Record
	secondInv  *core.Record
	otherInv   *core.Record
	personal   *core.Record
	otherStash *core.Record
	party      *core.Record
	hiddenLoot *core.Record
	shownLoot  *core.Record
	foreign    *core.Record

	sword     *core.Record
	torch     *core.Record
	spell     *core.Record
	book      *core.Record
	otherBook *core.Record
}

func newFixture(t *testing.T, app core.App) *fixture {
	t.Helper()
	system, err := app.FindFirstRecordByFilter("systems", "key = 'dnd5e'")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{app: app, system: system}
	f.gm = makeRecord(t, app, "profiles", map[string]any{"name": "GM"})
	f.player = makeRecord(t, app, "profiles", map[string]any{"name": "Player"})
	f.other = makeRecord(t, app, "profiles", map[string]any{"name": "Other"})
	f.game = makeRecord(t, app, "games", map[string]any{"name": "Game", "system": system.Id, "gm_profile": f.gm.Id})
	f.otherGame = makeRecord(t, app, "games", map[string]any{"name": "Other game", "system": system.Id, "gm_profile": f.gm.Id})

	for _, profile := range []*core.Record{f.player, f.other} {
		if _, err := participation.Join(app, f.game.Id, profile.Id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := participation.Join(app, f.otherGame.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}

	f.selected = makeRecord(t, app, "characters", map[string]any{"name": "Selected", "game": f.game.Id, "owner": f.player.Id})
	f.second = makeRecord(t, app, "characters", map[string]any{"name": "Second", "game": f.game.Id, "owner": f.player.Id})
	f.otherPC = makeRecord(t, app, "characters", map[string]any{"name": "Other PC", "game": f.game.Id, "owner": f.other.Id})
	f.foreignPC = makeRecord(t, app, "characters", map[string]any{"name": "Foreign", "game": f.otherGame.Id, "owner": f.player.Id})
	f.unowned = makeRecord(t, app, "characters", map[string]any{"name": "Unowned", "game": f.game.Id})

	f.inventory = makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "name": "Selected inventory", "character": f.selected.Id})
	f.secondInv = makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "name": "Second inventory", "character": f.second.Id})
	f.otherInv = makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "name": "Other inventory", "character": f.otherPC.Id})
	f.personal = makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "name": "Selected stash", "character": f.selected.Id, "location": "Inn"})
	f.otherStash = makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "name": "Other stash", "character": f.otherPC.Id})
	f.party = makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "name": "Party stash"})
	f.hiddenLoot = makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "loot", "name": "Hidden loot", "visible": false})
	f.shownLoot = makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "loot", "name": "Shown loot", "visible": true})
	f.foreign = makeRecord(t, app, "stores", map[string]any{"game": f.otherGame.Id, "kind": "stash", "name": "Foreign party stash"})

	f.sword = makeRecord(t, app, "inventory_items", map[string]any{"store": f.inventory.Id, "name": "Sword", "quantity": 1})
	f.torch = makeRecord(t, app, "inventory_items", map[string]any{"store": f.party.Id, "name": "Torch", "quantity": 3})

	f.spell = makeRecord(t, app, "catalog", map[string]any{
		"system": f.system.Id, "type": "spell", "source": "TEST", "source_id": "spark",
		"name": "Spark", "original_json": map[string]any{"entries": []string{"A spark."}},
	})
	f.book = makeRecord(t, app, "spellbooks", map[string]any{"character": f.selected.Id, "name": "Selected book"})
	f.otherBook = makeRecord(t, app, "spellbooks", map[string]any{"character": f.second.Id, "name": "Second book"})
	makeRecord(t, app, "spellbook_spells", map[string]any{"spellbook": f.book.Id, "spell": f.spell.Id})
	return f
}

func selectCharacter(t *testing.T, f *fixture, characterID string) {
	t.Helper()
	if err := participation.SelectCharacter(f.app, f.game.Id, f.player.Id, characterID); err != nil {
		t.Fatal(err)
	}
}

func storeIDs(stores []StoreView) string {
	ids := ""
	for index, store := range stores {
		if index > 0 {
			ids += ","
		}
		ids += store.ID
	}
	return ids
}

func TestPlayerViewWithoutSelectionShowsOnlySharedBelongings(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	view, err := PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := storeIDs(view.Stores), f.party.Id+","+f.shownLoot.Id; got != want {
		t.Fatalf("no-selection stores = %s, want %s", got, want)
	}
	if view.SelectedCharacter != nil {
		t.Fatalf("expected no selected character, got %s", view.SelectedCharacter.ID)
	}
	if len(view.Spellbooks) != 0 {
		t.Fatalf("expected no spellbooks without a selection, got %d", len(view.Spellbooks))
	}
	for _, store := range view.Stores {
		if store.ID == f.hiddenLoot.Id || store.ID == f.foreign.Id {
			t.Fatalf("store %s should not be visible", store.ID)
		}
	}
	if len(view.Stores[0].Items) != 1 || view.Stores[0].Items[0].Id != f.torch.Id {
		t.Fatalf("party stash items not included: %+v", view.Stores[0].Items)
	}
}

func TestPlayerViewSwitchesWithSelection(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	selectCharacter(t, f, f.selected.Id)

	view, err := PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	if view.SelectedCharacter == nil || view.SelectedCharacter.ID != f.selected.Id {
		t.Fatalf("selected character = %+v", view.SelectedCharacter)
	}
	if got, want := storeIDs(view.Stores), f.inventory.Id+","+f.personal.Id+","+f.party.Id+","+f.shownLoot.Id; got != want {
		t.Fatalf("selected stores = %s, want %s", got, want)
	}
	if len(view.Spellbooks) != 1 || view.Spellbooks[0].ID != f.book.Id {
		t.Fatalf("expected only the selected spellbook, got %+v", view.Spellbooks)
	}
	if len(view.Spellbooks[0].Spells) != 1 || view.Spellbooks[0].Spells[0].Id != f.spell.Id {
		t.Fatalf("spellbook contents missing: %+v", view.Spellbooks[0].Spells)
	}
	if len(view.Stores[0].Items) != 1 || view.Stores[0].Items[0].Id != f.sword.Id {
		t.Fatalf("inventory items not included: %+v", view.Stores[0].Items)
	}

	selectCharacter(t, f, f.second.Id)
	view, err = PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	if view.SelectedCharacter == nil || view.SelectedCharacter.ID != f.second.Id {
		t.Fatalf("selected character after switch = %+v", view.SelectedCharacter)
	}
	if got, want := storeIDs(view.Stores), f.secondInv.Id+","+f.party.Id+","+f.shownLoot.Id; got != want {
		t.Fatalf("switched stores = %s, want %s", got, want)
	}
	if len(view.Spellbooks) != 1 || view.Spellbooks[0].ID != f.otherBook.Id {
		t.Fatalf("expected switched spellbook, got %+v", view.Spellbooks)
	}
}

func TestGMViewSeesEveryStoreAndCharacterInTheGame(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	view, err := GMView(app, f.game.Id, f.gm.Id)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := storeIDs(view.Stores), f.otherInv.Id+","+f.secondInv.Id+","+f.inventory.Id+","+
		f.otherStash.Id+","+f.personal.Id+","+f.party.Id+","+f.hiddenLoot.Id+","+f.shownLoot.Id; got != want {
		t.Fatalf("GM stores = %s, want %s", got, want)
	}
	if len(view.Characters) != 4 {
		t.Fatalf("GM should see all game characters, got %d", len(view.Characters))
	}
	if len(view.Spellbooks) != 2 {
		t.Fatalf("GM should see all game spellbooks, got %d", len(view.Spellbooks))
	}
	for _, store := range view.Stores {
		if store.ID == f.foreign.Id {
			t.Fatal("GM view leaked a store from another game")
		}
	}
}

func TestViewRejectsWrongRoleAndNonMember(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	if _, err := GMView(app, f.game.Id, f.player.Id); err != ErrNotGM {
		t.Fatalf("non-GM GM view error = %v", err)
	}
	if _, err := GMView(app, f.game.Id, f.gm.Id); err != nil {
		t.Fatalf("GM view failed: %v", err)
	}
	outsider := makeRecord(t, app, "profiles", map[string]any{"name": "Outsider"})
	if _, err := PlayerView(app, f.game.Id, outsider.Id); err == nil {
		t.Fatal("non-member player view should fail")
	}
	if _, err := ViewFor(app, f.game.Id, f.gm.Id, "owner"); err == nil {
		t.Fatal("unknown role should fail")
	}
}

func pairIDs(pairs []TransferPair) string {
	ids := ""
	for index, pair := range pairs {
		if index > 0 {
			ids += ","
		}
		ids += pair.From + ">" + pair.To
	}
	return ids
}

func choiceIDs(stores []StoreChoice) string {
	ids := ""
	for index, store := range stores {
		if index > 0 {
			ids += ","
		}
		ids += store.ID
	}
	return ids
}

func TestPlayerTransferChoicesPairTheSelectedInventory(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	choices, err := TransferChoicesFor(app, f.game.Id, f.player.Id, RolePlayer)
	if err != nil {
		t.Fatal(err)
	}
	if choices.Inventory != nil || len(choices.Stores) != 0 || len(choices.Pairs) != 0 {
		t.Fatalf("no selection should have no transfer choices: %+v", choices)
	}

	selectCharacter(t, f, f.selected.Id)
	choices, err = TransferChoicesFor(app, f.game.Id, f.player.Id, RolePlayer)
	if err != nil {
		t.Fatal(err)
	}
	if choices.Inventory == nil || choices.Inventory.ID != f.inventory.Id {
		t.Fatalf("player inventory choice = %+v", choices.Inventory)
	}
	if got, want := choiceIDs(choices.Stores), f.personal.Id+","+f.party.Id+","+f.shownLoot.Id; got != want {
		t.Fatalf("player target stores = %s, want %s", got, want)
	}
	wantPairs := f.inventory.Id + ">" + f.personal.Id + "," + f.personal.Id + ">" + f.inventory.Id + "," +
		f.inventory.Id + ">" + f.party.Id + "," + f.party.Id + ">" + f.inventory.Id + "," +
		f.inventory.Id + ">" + f.shownLoot.Id + "," + f.shownLoot.Id + ">" + f.inventory.Id
	if got := pairIDs(choices.Pairs); got != wantPairs {
		t.Fatalf("player pairs = %s, want %s", got, wantPairs)
	}
	for _, store := range choices.Stores {
		if store.ID == f.hiddenLoot.Id || store.ID == f.otherStash.Id || store.ID == f.secondInv.Id || store.ID == f.foreign.Id {
			t.Fatalf("player choices exposed %s", store.ID)
		}
	}
}

func TestGMTransferChoicesCoverEveryGameStoreButStayInGame(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	choices, err := TransferChoicesFor(app, f.game.Id, f.gm.Id, RoleGM)
	if err != nil {
		t.Fatal(err)
	}
	if choices.Inventory != nil {
		t.Fatal("GM has no single player inventory choice")
	}
	if got, want := choiceIDs(choices.Stores), f.otherInv.Id+","+f.secondInv.Id+","+f.inventory.Id+","+
		f.otherStash.Id+","+f.personal.Id+","+f.party.Id+","+f.hiddenLoot.Id+","+f.shownLoot.Id; got != want {
		t.Fatalf("GM choices = %s, want %s", got, want)
	}
	if len(choices.Pairs) != len(choices.Stores)*(len(choices.Stores)-1) {
		t.Fatalf("GM pairs = %d", len(choices.Pairs))
	}
	for _, pair := range choices.Pairs {
		if pair.From == f.foreign.Id || pair.To == f.foreign.Id {
			t.Fatal("GM choices crossed into another game")
		}
	}
	if _, err := TransferChoicesFor(app, f.game.Id, f.player.Id, RoleGM); err != ErrNotGM {
		t.Fatalf("non-GM choices error = %v", err)
	}
}

func itemStoreID(t *testing.T, app core.App, itemID string) string {
	t.Helper()
	item, err := app.FindRecordById("inventory_items", itemID)
	if err != nil {
		t.Fatal(err)
	}
	return item.GetString("store")
}

func TestPlayerItemTransfersStayBetweenInventoryAndAccessibleStores(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	selectCharacter(t, f, f.selected.Id)

	if err := TransferItem(app, ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.personal.Id},
	}); err != nil {
		t.Fatal(err)
	}
	if got := itemStoreID(t, app, f.sword.Id); got != f.personal.Id {
		t.Fatalf("sword store = %s, want personal stash", got)
	}

	if err := TransferItem(app, ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.inventory.Id},
	}); err != nil {
		t.Fatal(err)
	}
	if got := itemStoreID(t, app, f.sword.Id); got != f.inventory.Id {
		t.Fatalf("sword store = %s, want inventory", got)
	}

	if err := TransferItem(app, ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.shownLoot.Id},
	}); err != nil {
		t.Fatal(err)
	}
	if got := itemStoreID(t, app, f.sword.Id); got != f.shownLoot.Id {
		t.Fatalf("sword store = %s, want revealed loot", got)
	}
	view, err := PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, store := range view.Stores {
		if store.ID != f.shownLoot.Id {
			continue
		}
		for _, item := range store.Items {
			if item.Id == f.sword.Id {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("item deposited in revealed loot was not available in the player view")
	}
}

func TestPlayerTransfersRejectInaccessibleAndNonInventoryPairs(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	if err := TransferItem(app, ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.personal.Id},
	}); err != ErrNoSelection {
		t.Fatalf("no-selection transfer error = %v", err)
	}
	selectCharacter(t, f, f.selected.Id)
	for name, destination := range map[string]string{
		"hidden loot":            f.hiddenLoot.Id,
		"another inventory":      f.secondInv.Id,
		"another personal stash": f.otherStash.Id,
		"another game":           f.foreign.Id,
	} {
		err := TransferItem(app, ItemTransferRequest{
			Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
			ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: destination},
		})
		if err == nil {
			t.Errorf("%s transfer should fail", name)
		}
		if got := itemStoreID(t, app, f.sword.Id); got != f.inventory.Id {
			t.Fatalf("%s failure moved the item to %s", name, got)
		}
	}
	if err := TransferItem(app, ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.torch.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.shownLoot.Id},
	}); err == nil {
		t.Fatal("players must not transfer directly between non-inventory stores")
	}
	if err := TransferItem(app, ItemTransferRequest{
		Game: f.otherGame.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.personal.Id},
	}); err == nil {
		t.Fatal("request for another game should fail")
	}
}

func TestGMItemTransfersReachAnyStoreInTheGame(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	if err := TransferItem(app, ItemTransferRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM,
		ItemID: f.torch.Id, Quantity: 3, Destination: transfers.Endpoint{Store: f.hiddenLoot.Id},
	}); err != nil {
		t.Fatal(err)
	}
	if got := itemStoreID(t, app, f.torch.Id); got != f.hiddenLoot.Id {
		t.Fatalf("GM transfer stored item in %s", got)
	}
	if err := TransferItem(app, ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RoleGM,
		ItemID: f.torch.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.party.Id},
	}); err != ErrNotGM {
		t.Fatalf("non-GM GM transfer error = %v", err)
	}
	if err := TransferItem(app, ItemTransferRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM,
		ItemID: f.torch.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.foreign.Id},
	}); err == nil {
		t.Fatal("GM transfer crossed game boundaries")
	}
}

func TestPlayerCoinTransfersUseAccessibleStoresOnly(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	selectCharacter(t, f, f.selected.Id)
	f.inventory.Set("balances", map[string]int{"gp": 5})
	if err := app.Save(f.inventory); err != nil {
		t.Fatal(err)
	}

	if err := TransferCoins(app, CoinTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		Denomination: "gp", Amount: 2,
		Source: transfers.Endpoint{Store: f.inventory.Id}, Destination: transfers.Endpoint{Store: f.party.Id},
	}); err != nil {
		t.Fatal(err)
	}
	balances := func(id string) map[string]int64 {
		record, err := app.FindRecordById("stores", id)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := currency.Decode(record.Get("balances"))
		if err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	if balances(f.inventory.Id)["gp"] != 3 || balances(f.party.Id)["gp"] != 2 {
		t.Fatalf("unexpected balances after transfer: inventory=%v party=%v", balances(f.inventory.Id), balances(f.party.Id))
	}

	err := TransferCoins(app, CoinTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		Denomination: "gp", Amount: 1,
		Source: transfers.Endpoint{Store: f.party.Id}, Destination: transfers.Endpoint{Store: f.hiddenLoot.Id},
	})
	if err == nil {
		t.Fatal("coin transfer into hidden loot should fail")
	}
	if balances(f.party.Id)["gp"] != 2 {
		t.Fatal("failed coin transfer mutated the source")
	}
}

func TestGMCoinTransfersRejectWrongRoleAndCrossGame(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	f.party.Set("balances", map[string]int{"gp": 4})
	if err := app.Save(f.party); err != nil {
		t.Fatal(err)
	}
	if err := TransferCoins(app, CoinTransferRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM,
		Denomination: "gp", Amount: 4,
		Source: transfers.Endpoint{Store: f.party.Id}, Destination: transfers.Endpoint{Store: f.hiddenLoot.Id},
	}); err != nil {
		t.Fatal(err)
	}
	if err := TransferCoins(app, CoinTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RoleGM,
		Denomination: "gp", Amount: 1,
		Source: transfers.Endpoint{Store: f.hiddenLoot.Id}, Destination: transfers.Endpoint{Store: f.party.Id},
	}); err != ErrNotGM {
		t.Fatalf("non-GM coin transfer error = %v", err)
	}
	if err := TransferCoins(app, CoinTransferRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM,
		Denomination: "gp", Amount: 1,
		Source: transfers.Endpoint{Store: f.hiddenLoot.Id}, Destination: transfers.Endpoint{Store: f.foreign.Id},
	}); err == nil {
		t.Fatal("cross-game coin transfer should fail")
	}
}

func TestPrepareLootStartsHiddenAndRevealMakesItShared(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	if _, err := PrepareLoot(app, LootRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RoleGM,
		Name: "Unearned cache", Location: "Under the bridge",
	}); err != ErrNotGM {
		t.Fatalf("non-GM loot preparation error = %v", err)
	}

	loot, err := PrepareLoot(app, LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM,
		Name: "Unearned cache", Location: "Under the bridge",
	})
	if err != nil {
		t.Fatal(err)
	}
	if loot.GetString("kind") != "loot" || loot.GetBool("visible") {
		t.Fatalf("new loot should be hidden: kind=%q visible=%v", loot.GetString("kind"), loot.GetBool("visible"))
	}
	if loot.GetString("location") != "Under the bridge" {
		t.Fatalf("loot location = %q", loot.GetString("location"))
	}

	view, err := PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	for _, store := range view.Stores {
		if store.ID == loot.Id {
			t.Fatal("hidden loot appeared in the player view")
		}
	}

	if _, err := RevealLoot(app, RevealRequest{Game: f.game.Id, Profile: f.player.Id, Role: RoleGM, Loot: loot.Id}); err != ErrNotGM {
		t.Fatalf("non-GM reveal error = %v", err)
	}
	if _, err := RevealLoot(app, RevealRequest{Game: f.otherGame.Id, Profile: f.gm.Id, Role: RoleGM, Loot: loot.Id}); err == nil {
		t.Fatal("reveal from the wrong game should fail")
	}
	if _, err := RevealLoot(app, RevealRequest{Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Loot: f.party.Id}); err == nil {
		t.Fatal("revealing a non-loot store should fail")
	}

	revealed, err := RevealLoot(app, RevealRequest{Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Loot: loot.Id})
	if err != nil {
		t.Fatal(err)
	}
	if !revealed.GetBool("visible") {
		t.Fatal("revealed loot is still hidden")
	}
	view, err = PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, store := range view.Stores {
		if store.ID == loot.Id {
			found = true
		}
	}
	if !found {
		t.Fatal("revealed loot is missing from the player view")
	}
}

func TestRevealAlsoBroadcastsGenericStoreUpdateForViewRefresh(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	loot, err := PrepareLoot(app, LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Name: "Pop-up cache",
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := apis.NewRouter(app); err != nil {
		t.Fatal(err)
	}
	client := subscriptions.NewDefaultClient()
	client.Subscribe("stores/*")
	app.SubscriptionsBroker().Register(client)
	t.Cleanup(func() {
		app.SubscriptionsBroker().Unregister(client.Id())
	})

	if _, err := RevealLoot(app, RevealRequest{Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Loot: loot.Id}); err != nil {
		t.Fatal(err)
	}

	select {
	case message := <-client.Channel():
		if message.Name != "stores/*" {
			t.Fatalf("realtime event name = %q", message.Name)
		}
		var event struct {
			Action string         `json:"action"`
			Record map[string]any `json:"record"`
		}
		if err := json.Unmarshal(message.Data, &event); err != nil {
			t.Fatal(err)
		}
		if event.Action != "update" {
			t.Fatalf("realtime action = %q, want update", event.Action)
		}
		if event.Record["id"] != loot.Id || event.Record["kind"] != "loot" || event.Record["visible"] != true {
			t.Fatalf("unexpected reveal record: %+v", event.Record)
		}
		if event.Record["game"] != f.game.Id {
			t.Fatalf("reveal event game = %v, want %s", event.Record["game"], f.game.Id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the realtime reveal event")
	}
}
