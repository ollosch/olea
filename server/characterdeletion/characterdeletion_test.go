package characterdeletion

import (
	"errors"
	"testing"

	"olise/currency"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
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
	RegisterHooks(app)
	t.Cleanup(func() {
		if err := app.ResetBootstrapState(); err != nil {
			t.Errorf("reset test app: %v", err)
		}
	})
	return app
}

type fixture struct {
	app       core.App
	system    *core.Record
	gm        *core.Record
	player    *core.Record
	other     *core.Record
	game      *core.Record
	otherGame *core.Record
}

func newFixture(t *testing.T, app core.App) fixture {
	t.Helper()
	system, err := app.FindFirstRecordByFilter("systems", "key = 'dnd5e'")
	if err != nil {
		t.Fatal(err)
	}
	gm := makeRecord(t, app, "profiles", map[string]any{"name": "GM"})
	player := makeRecord(t, app, "profiles", map[string]any{"name": "Player"})
	other := makeRecord(t, app, "profiles", map[string]any{"name": "Other"})
	game := makeRecord(t, app, "games", map[string]any{"name": "Game", "system": system.Id, "gm_profile": gm.Id})
	otherGame := makeRecord(t, app, "games", map[string]any{"name": "Other game", "system": system.Id, "gm_profile": gm.Id})
	return fixture{app: app, system: system, gm: gm, player: player, other: other, game: game, otherGame: otherGame}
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

func addItem(t *testing.T, app core.App, storeID, containerID, name string, quantity int, container bool) *core.Record {
	t.Helper()
	return makeRecord(t, app, "inventory_items", map[string]any{
		"store":        storeID,
		"container":    containerID,
		"name":         name,
		"quantity":     quantity,
		"is_container": container,
	})
}

func selectedMembership(t *testing.T, app core.App, gameID, profileID, characterID string) *core.Record {
	t.Helper()
	return makeRecord(t, app, "game_memberships", map[string]any{
		"game":               gameID,
		"profile":            profileID,
		"selected_character": characterID,
	})
}

func mustPreview(t *testing.T, app core.App, request PreviewRequest) PreviewResult {
	t.Helper()
	preview, err := Preview(app, request)
	if err != nil {
		t.Fatal(err)
	}
	return preview
}

func mustDelete(t *testing.T, app core.App, request DeleteRequest) Result {
	t.Helper()
	result, err := Delete(app, request)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPreviewWarnsAboutBelongingsAcrossInventoryAndPersonalStashes(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	character := makeRecord(t, app, "characters", map[string]any{"name": "Aria", "game": f.game.Id, "owner": f.player.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "character": character.Id, "name": "Inventory", "balances": map[string]int{"gp": 4, "old": 1}})
	stash := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "character": character.Id, "name": "Chest", "balances": map[string]int{"sp": 5, "old": 2}})
	party := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "name": "Party", "balances": map[string]int{"gp": 99}})
	bag := addItem(t, app, inventory.Id, "", "Bag", 1, true)
	box := addItem(t, app, inventory.Id, bag.Id, "Box", 1, true)
	gem := addItem(t, app, inventory.Id, box.Id, "Gem", 3, false)
	addItem(t, app, inventory.Id, "", "Rope", 2, false)
	addItem(t, app, stash.Id, "", "Torch", 1, false)
	addItem(t, app, party.Id, "", "Party rope", 1, false)

	request := PreviewRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id}
	preview := mustPreview(t, app, request)
	if !preview.HasBelongings {
		t.Fatal("preview did not warn about belongings")
	}
	if preview.CharacterName != "Aria" || preview.ItemCount != 5 || preview.Quantity != 8 {
		t.Fatalf("unexpected preview totals: %+v", preview)
	}
	if preview.Balances["gp"] != 4 || preview.Balances["sp"] != 5 || preview.Balances["old"] != 3 {
		t.Fatalf("unexpected preview balances: %#v", preview.Balances)
	}
	if len(preview.Stores) != 2 {
		t.Fatalf("expected only personal stores, got %d", len(preview.Stores))
	}
	foundNested := false
	for _, store := range preview.Stores {
		if store.ID == party.Id {
			t.Fatal("party stash was included in personal deletion preview")
		}
		for _, item := range store.Items {
			if item.ID == gem.Id {
				foundNested = item.Container == box.Id
			}
		}
	}
	if !foundNested {
		t.Fatal("preview did not retain nested container relationship")
	}

	if _, err := Preview(app, PreviewRequest{Game: f.game.Id, GM: f.player.Id, Character: character.Id}); !errors.Is(err, ErrNotGM) {
		t.Fatalf("non-GM preview should fail, got %v", err)
	}
}

func TestDeleteWithoutBelongingsRemovesCharacterAndClearsSelection(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	character := makeRecord(t, app, "characters", map[string]any{"name": "Empty", "game": f.game.Id, "owner": f.player.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "character": character.Id, "name": "Inventory"})
	personal := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "character": character.Id, "name": "Chest"})
	party := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "name": "Party"})
	partyItem := addItem(t, app, party.Id, "", "Shared torch", 1, false)
	book := makeRecord(t, app, "spellbooks", map[string]any{"character": character.Id, "name": "Known"})
	membership := selectedMembership(t, app, f.game.Id, f.player.Id, character.Id)

	result := mustDelete(t, app, DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id})
	if result.Discarded || result.Loot != "" || len(result.DeletedStores) != 2 {
		t.Fatalf("unexpected deletion result: %+v", result)
	}
	for collection, id := range map[string]string{
		"characters": character.Id, "stores": inventory.Id, "spellbooks": book.Id,
	} {
		if _, err := app.FindRecordById(collection, id); err == nil {
			t.Errorf("%s %s survived deletion", collection, id)
		}
	}
	if _, err := app.FindRecordById("stores", personal.Id); err == nil {
		t.Error("personal stash survived deletion")
	}
	for collection, id := range map[string]string{"stores": party.Id, "inventory_items": partyItem.Id, "game_memberships": membership.Id} {
		if _, err := app.FindRecordById(collection, id); err != nil {
			t.Errorf("%s %s did not survive deletion: %v", collection, id, err)
		}
	}
	updatedMembership, err := app.FindRecordById("game_memberships", membership.Id)
	if err != nil {
		t.Fatal(err)
	}
	if updatedMembership.GetString("selected_character") != "" {
		t.Fatalf("deleted character remained selected: %q", updatedMembership.GetString("selected_character"))
	}
}

func TestDeletePreservesBelongingsToExistingLoot(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	character := makeRecord(t, app, "characters", map[string]any{"name": "Packed", "game": f.game.Id, "owner": f.player.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "character": character.Id, "name": "Inventory", "balances": map[string]int{"gp": 2, "old": 1}})
	stash := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "character": character.Id, "name": "Chest", "balances": map[string]int{"sp": 3, "old": 2}})
	secondStash := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "character": character.Id, "name": "Camp", "balances": map[string]int{"cp": 4, "old": 1}})
	party := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "name": "Party"})
	loot := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "loot", "name": "Old cache", "visible": false, "balances": map[string]int{"gp": 5, "old": 4, "pp": 1}})
	bag := addItem(t, app, inventory.Id, "", "Bag", 1, true)
	box := addItem(t, app, inventory.Id, bag.Id, "Box", 1, true)
	gem := addItem(t, app, inventory.Id, box.Id, "Gem", 3, false)
	torch := addItem(t, app, stash.Id, "", "Torch", 2, false)
	rations := addItem(t, app, secondStash.Id, "", "Rations", 5, false)
	partyItem := addItem(t, app, party.Id, "", "Party rope", 1, false)
	membership := selectedMembership(t, app, f.game.Id, f.player.Id, character.Id)

	result := mustDelete(t, app, DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, ExistingLoot: loot.Id})
	if result.Loot != loot.Id || result.CreatedLoot || result.MovedItems != 5 || result.MovedBalances["old"] != 4 {
		t.Fatalf("unexpected preservation result: %+v", result)
	}
	if len(result.DeletedStores) != 3 {
		t.Fatalf("expected three personal stores deleted, got %d", len(result.DeletedStores))
	}
	for _, item := range []*core.Record{bag, box, gem, torch, rations} {
		moved, err := app.FindRecordById("inventory_items", item.Id)
		if err != nil {
			t.Fatalf("item %s was lost: %v", item.Id, err)
		}
		if moved.GetString("store") != loot.Id || moved.GetInt("quantity") != item.GetInt("quantity") {
			t.Errorf("item %s was not preserved intact: store %s quantity %d", item.Id, moved.GetString("store"), moved.GetInt("quantity"))
		}
	}
	movedGem, err := app.FindRecordById("inventory_items", gem.Id)
	if err != nil {
		t.Fatal(err)
	}
	if movedGem.GetString("container") != box.Id {
		t.Fatal("nested relationship changed during preservation")
	}
	updatedLoot, err := app.FindRecordById("stores", loot.Id)
	if err != nil {
		t.Fatal(err)
	}
	balances, err := currency.Decode(updatedLoot.Get("balances"))
	if err != nil {
		t.Fatal(err)
	}
	if balances["gp"] != 7 || balances["sp"] != 3 || balances["cp"] != 4 || balances["old"] != 8 || balances["pp"] != 1 {
		t.Fatalf("unexpected preserved balances: %#v", balances)
	}
	for _, id := range []string{inventory.Id, stash.Id, secondStash.Id} {
		if _, err := app.FindRecordById("stores", id); err == nil {
			t.Errorf("personal store %s survived deletion", id)
		}
	}
	if _, err := app.FindRecordById("stores", party.Id); err != nil {
		t.Fatal("party stash did not survive deletion")
	}
	if _, err := app.FindRecordById("inventory_items", partyItem.Id); err != nil {
		t.Fatal("party stash item did not survive deletion")
	}
	updatedMembership, err := app.FindRecordById("game_memberships", membership.Id)
	if err != nil {
		t.Fatal(err)
	}
	if updatedMembership.GetString("selected_character") != "" {
		t.Fatal("selection was not cleared")
	}
}

func TestDeleteCreatesHiddenLootForBelongings(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	character := makeRecord(t, app, "characters", map[string]any{"name": "Lost", "game": f.game.Id, "owner": f.player.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "character": character.Id, "name": "Inventory", "balances": map[string]int{"gp": 1, "old": 2}})
	item := addItem(t, app, inventory.Id, "", "Sword", 1, false)

	result := mustDelete(t, app, DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, CreateLoot: true, LootName: "Hoard", LootLocation: "Cave"})
	if !result.CreatedLoot || result.Loot == "" || result.MovedItems != 1 || result.MovedBalances["old"] != 2 {
		t.Fatalf("unexpected new Loot result: %+v", result)
	}
	loot, err := app.FindRecordById("stores", result.Loot)
	if err != nil {
		t.Fatal(err)
	}
	if loot.GetString("game") != f.game.Id || loot.GetString("kind") != "loot" || loot.GetString("name") != "Hoard" || loot.GetString("location") != "Cave" || loot.GetBool("visible") {
		t.Fatalf("new Loot has wrong fields: %#v", loot)
	}
	balances, err := currency.Decode(loot.Get("balances"))
	if err != nil {
		t.Fatal(err)
	}
	if balances["gp"] != 1 || balances["old"] != 2 {
		t.Fatalf("new Loot did not receive balances: %#v", balances)
	}
	moved, err := app.FindRecordById("inventory_items", item.Id)
	if err != nil {
		t.Fatal(err)
	}
	if moved.GetString("store") != loot.Id {
		t.Fatal("item was not moved to new Loot")
	}
	if _, err := app.FindRecordById("characters", character.Id); err == nil {
		t.Fatal("character survived deletion")
	}
}

func TestDeleteCanExplicitlyDiscardBelongings(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	character := makeRecord(t, app, "characters", map[string]any{"name": "Discarded", "game": f.game.Id, "owner": f.player.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "character": character.Id, "name": "Inventory", "balances": map[string]int{"gp": 3}})
	personal := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "character": character.Id, "name": "Chest"})
	party := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "name": "Party"})
	item := addItem(t, app, inventory.Id, "", "Rope", 1, false)
	stashItem := addItem(t, app, personal.Id, "", "Torch", 1, false)
	partyItem := addItem(t, app, party.Id, "", "Shared", 1, false)

	result := mustDelete(t, app, DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, Discard: true})
	if !result.Discarded || result.Loot != "" {
		t.Fatalf("unexpected discard result: %+v", result)
	}
	for collection, id := range map[string]string{
		"characters": character.Id, "stores": inventory.Id, "inventory_items": item.Id,
	} {
		if _, err := app.FindRecordById(collection, id); err == nil {
			t.Errorf("%s %s survived discard", collection, id)
		}
	}
	if _, err := app.FindRecordById("stores", personal.Id); err == nil {
		t.Error("personal stash survived discard")
	}
	if _, err := app.FindRecordById("inventory_items", stashItem.Id); err == nil {
		t.Error("personal stash item survived discard")
	}
	if _, err := app.FindRecordById("stores", party.Id); err != nil {
		t.Fatal("party stash did not survive discard")
	}
	if _, err := app.FindRecordById("inventory_items", partyItem.Id); err != nil {
		t.Fatal("party item did not survive discard")
	}
	loot, err := app.FindRecordsByFilter("stores", "game = {:game} && kind = 'loot'", "", 0, 0, map[string]any{"game": f.game.Id})
	if err != nil {
		t.Fatal(err)
	}
	if len(loot) != 0 {
		t.Fatal("discard created Loot")
	}
}

func TestDeleteWithBelongingsRequiresAnExplicitDecisionAndLeavesEverythingIntact(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	character := makeRecord(t, app, "characters", map[string]any{"name": "Undecided", "game": f.game.Id, "owner": f.player.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "character": character.Id, "name": "Inventory", "balances": map[string]int{"old": 1}})
	item := addItem(t, app, inventory.Id, "", "Rope", 2, false)
	membership := selectedMembership(t, app, f.game.Id, f.player.Id, character.Id)

	_, err := Delete(app, DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id})
	if !errors.Is(err, ErrBelongingsRequireDecision) {
		t.Fatalf("expected belongings decision error, got %v", err)
	}
	if _, err := app.FindRecordById("characters", character.Id); err != nil {
		t.Fatal("character was deleted without a belongings decision")
	}
	if _, err := app.FindRecordById("stores", inventory.Id); err != nil {
		t.Fatal("inventory was deleted without a belongings decision")
	}
	unchanged, err := app.FindRecordById("inventory_items", item.Id)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.GetString("store") != inventory.Id || unchanged.GetInt("quantity") != 2 {
		t.Fatal("item changed without a belongings decision")
	}
	unchangedInventory, err := app.FindRecordById("stores", inventory.Id)
	if err != nil {
		t.Fatal(err)
	}
	balances, err := currency.Decode(unchangedInventory.Get("balances"))
	if err != nil {
		t.Fatal(err)
	}
	if balances["old"] != 1 {
		t.Fatalf("Currency changed without a belongings decision: %#v", balances)
	}
	updatedMembership, err := app.FindRecordById("game_memberships", membership.Id)
	if err != nil {
		t.Fatal(err)
	}
	if updatedMembership.GetString("selected_character") != character.Id {
		t.Fatal("selection changed without a belongings decision")
	}
}

func TestFailedPreservationRollsBackCharacterAndBelongings(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	character := makeRecord(t, app, "characters", map[string]any{"name": "Doomed", "game": f.game.Id, "owner": f.player.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "character": character.Id, "name": "Inventory", "balances": map[string]int{"old": 1}})
	bag := addItem(t, app, inventory.Id, "", "Bag", 1, true)
	gem := addItem(t, app, inventory.Id, bag.Id, "Gem", 2, false)
	loot := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "loot", "name": "Full cache", "balances": map[string]int{"old": currency.MaxBalance}})
	membership := selectedMembership(t, app, f.game.Id, f.player.Id, character.Id)

	_, err := Delete(app, DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, ExistingLoot: loot.Id})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected preservation failure, got %v", err)
	}
	if _, err := app.FindRecordById("characters", character.Id); err != nil {
		t.Fatal("character was deleted after failed preservation")
	}
	for _, item := range []*core.Record{bag, gem} {
		unchanged, err := app.FindRecordById("inventory_items", item.Id)
		if err != nil {
			t.Fatalf("item %s was lost after failed preservation: %v", item.Id, err)
		}
		if unchanged.GetString("store") != inventory.Id {
			t.Fatalf("item %s moved after failed preservation", item.Id)
		}
	}
	unchangedInventory, err := app.FindRecordById("stores", inventory.Id)
	if err != nil {
		t.Fatal(err)
	}
	balances, err := currency.Decode(unchangedInventory.Get("balances"))
	if err != nil {
		t.Fatal(err)
	}
	if balances["old"] != 1 {
		t.Fatalf("source Currency changed after failed preservation: %#v", balances)
	}
	unchangedLoot, err := app.FindRecordById("stores", loot.Id)
	if err != nil {
		t.Fatal(err)
	}
	lootBalances, err := currency.Decode(unchangedLoot.Get("balances"))
	if err != nil {
		t.Fatal(err)
	}
	if lootBalances["old"] != currency.MaxBalance {
		t.Fatalf("destination Currency changed after failed preservation: %#v", lootBalances)
	}
	updatedMembership, err := app.FindRecordById("game_memberships", membership.Id)
	if err != nil {
		t.Fatal(err)
	}
	if updatedMembership.GetString("selected_character") != character.Id {
		t.Fatal("selection changed after failed preservation")
	}
}

func TestDeleteRejectsWrongGMGameAndDestination(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	character := makeRecord(t, app, "characters", map[string]any{"name": "Scoped", "game": f.game.Id, "owner": f.player.Id})
	inventory := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "inventory", "character": character.Id, "name": "Inventory"})
	addItem(t, app, inventory.Id, "", "Rope", 1, false)
	foreignCharacter := makeRecord(t, app, "characters", map[string]any{"name": "Foreign", "game": f.otherGame.Id, "owner": f.player.Id})
	otherLoot := makeRecord(t, app, "stores", map[string]any{"game": f.otherGame.Id, "kind": "loot", "name": "Other loot"})
	notLoot := makeRecord(t, app, "stores", map[string]any{"game": f.game.Id, "kind": "stash", "name": "Not loot"})

	cases := []struct {
		name    string
		request DeleteRequest
		want    error
	}{
		{name: "non-GM", request: DeleteRequest{Game: f.game.Id, GM: f.player.Id, Character: character.Id, Discard: true}, want: ErrNotGM},
		{name: "wrong game character", request: DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: foreignCharacter.Id, Discard: true}, want: ErrInvalid},
		{name: "cross-game Loot", request: DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, ExistingLoot: otherLoot.Id}, want: ErrInvalid},
		{name: "non-Loot destination", request: DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, ExistingLoot: notLoot.Id}, want: ErrInvalid},
		{name: "discard and Loot", request: DeleteRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, Discard: true, ExistingLoot: notLoot.Id}, want: ErrInvalid},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Delete(app, test.request); !errors.Is(err, test.want) {
				t.Fatalf("expected %v, got %v", test.want, err)
			}
		})
	}
	if _, err := app.FindRecordById("characters", character.Id); err != nil {
		t.Fatal("character was deleted after rejected requests")
	}
	if _, err := app.FindRecordById("stores", inventory.Id); err != nil {
		t.Fatal("inventory was deleted after rejected requests")
	}
}

func TestRegisterHooksGuardsRawCharacterDeleteRequests(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	character := makeRecord(t, app, "characters", map[string]any{"name": "Guarded", "game": f.game.Id})
	collection, err := app.FindCollectionByNameOrId("characters")
	if err != nil {
		t.Fatal(err)
	}
	event := &core.RecordRequestEvent{
		Record:       character,
		RequestEvent: &core.RequestEvent{App: app},
	}
	event.Collection = collection
	err = app.OnRecordDeleteRequest("characters").Trigger(event, func(e *core.RecordRequestEvent) error {
		return e.Next()
	})
	if err == nil {
		t.Fatal("raw API character deletion was not guarded")
	}
	if _, err := app.FindRecordById("characters", character.Id); err != nil {
		t.Fatal("guarded request deleted the character")
	}
}
