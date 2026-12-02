package integration

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/subscriptions"

	"olise/playerview"
	"olise/stores"
	"olise/transfers"
)

func TestPlayerViewOnlyExposesSelectedCharactersBelongings(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)

	hero := character(t, f, "Hero", f.player)
	otherHero := character(t, f, "Other hero", f.other)
	heroInventory := inventoryFor(t, app, hero.Id)
	otherInventory := inventoryFor(t, app, otherHero.Id)
	personal, err := createStash(t, app, f.game.Id, hero.Id, "Hero chest")
	if err != nil {
		t.Fatal(err)
	}
	otherPersonal, err := createStash(t, app, f.game.Id, otherHero.Id, "Other chest")
	if err != nil {
		t.Fatal(err)
	}
	party, err := createStash(t, app, f.game.Id, "", "Party cart")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := createLoot(t, app, f.game.Id, "Hidden cache")
	if err != nil {
		t.Fatal(err)
	}
	shown, err := createLoot(t, app, f.game.Id, "Shown cache")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stores.RevealLoot(app, shown.Id); err != nil {
		t.Fatal(err)
	}
	foreign, err := createStash(t, app, f.otherGame.Id, "", "Foreign stash")
	if err != nil {
		t.Fatal(err)
	}
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)

	view, err := playerview.PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	if view.SelectedCharacter == nil || view.SelectedCharacter.ID != hero.Id {
		t.Fatalf("selected character = %+v", view.SelectedCharacter)
	}
	if len(view.Characters) != 1 || view.Characters[0].ID != hero.Id {
		t.Fatalf("player characters = %+v", view.Characters)
	}
	got := map[string]bool{}
	for _, store := range view.Stores {
		got[store.ID] = true
	}
	for name, id := range map[string]string{
		"hero inventory": heroInventory.Id, "personal stash": personal.Id,
		"party stash": party.Id, "revealed loot": shown.Id,
	} {
		if !got[id] {
			t.Errorf("%s %s is missing from player view", name, id)
		}
	}
	for name, id := range map[string]string{
		"other inventory": otherInventory.Id, "other stash": otherPersonal.Id,
		"hidden loot": hidden.Id, "foreign stash": foreign.Id,
	} {
		if got[id] {
			t.Errorf("%s %s leaked into player view", name, id)
		}
	}

	choices, err := playerview.TransferChoicesFor(app, f.game.Id, f.player.Id, playerview.RolePlayer)
	if err != nil {
		t.Fatal(err)
	}
	if choices.Inventory == nil || choices.Inventory.ID != heroInventory.Id {
		t.Fatalf("choices inventory = %+v", choices.Inventory)
	}
	pairs := map[string]bool{}
	for _, pair := range choices.Pairs {
		pairs[pair.From+"->"+pair.To] = true
	}
	for _, destination := range []string{personal.Id, party.Id, shown.Id} {
		if !pairs[heroInventory.Id+"->"+destination] || !pairs[destination+"->"+heroInventory.Id] {
			t.Errorf("missing two-way pair between inventory and %s", destination)
		}
	}
	if pairs[heroInventory.Id+"->"+hidden.Id] || pairs[heroInventory.Id+"->"+otherInventory.Id] {
		t.Fatal("choices exposed an inaccessible store")
	}
}

func TestPlayerNestedContainerTransferPreservesContents(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)

	hero := character(t, f, "Hero", f.player)
	inventory := inventoryFor(t, app, hero.Id)
	party, err := createStash(t, app, f.game.Id, "", "Party cart")
	if err != nil {
		t.Fatal(err)
	}
	bag := addItem(t, app, inventory.Id, "", "Bag", 1, true)
	box := addItem(t, app, inventory.Id, bag.Id, "Box", 1, true)
	token := addItem(t, app, inventory.Id, box.Id, "Token", 2, false)
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)

	if err := playerview.TransferItem(app, playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
		ItemID: bag.Id, Quantity: 1, Destination: transfers.Endpoint{Store: party.Id},
	}); err != nil {
		t.Fatal(err)
	}
	for _, original := range []struct {
		record *core.Record
		parent string
	}{{bag, ""}, {box, bag.Id}, {token, box.Id}} {
		moved, err := app.FindRecordById("inventory_items", original.record.Id)
		if err != nil {
			t.Fatalf("%s was lost: %v", original.record.GetString("name"), err)
		}
		if moved.GetString("store") != party.Id {
			t.Fatalf("%s store = %q, want party", moved.GetString("name"), moved.GetString("store"))
		}
		if moved.GetString("container") != original.parent {
			t.Fatalf("%s container = %q, want %q", moved.GetString("name"), moved.GetString("container"), original.parent)
		}
	}
	if moved, err := app.FindRecordById("inventory_items", token.Id); err != nil || moved.GetInt("quantity") != 2 {
		t.Fatalf("nested stack quantity changed or item lost: %v", err)
	}

	if err := playerview.TransferItem(app, playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
		ItemID: bag.Id, Quantity: 1, Destination: transfers.Endpoint{Store: inventory.Id},
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{bag.Id, box.Id, token.Id} {
		moved, err := app.FindRecordById("inventory_items", id)
		if err != nil {
			t.Fatal(err)
		}
		if moved.GetString("store") != inventory.Id {
			t.Fatalf("item %s did not return to the inventory", id)
		}
	}
}

func TestPlayerCannotMoveAnotherCharactersInventoryAndGMCan(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)

	hero := character(t, f, "Hero", f.player)
	otherHero := character(t, f, "Other hero", f.other)
	heroInventory := inventoryFor(t, app, hero.Id)
	otherInventory := inventoryFor(t, app, otherHero.Id)
	sword := addItem(t, app, otherInventory.Id, "", "Sword", 1, false)
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)

	err := playerview.TransferItem(app, playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
		ItemID: sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: heroInventory.Id},
	})
	if err == nil {
		t.Fatal("player moved an item out of another character's inventory")
	}
	if persisted, findErr := app.FindRecordById("inventory_items", sword.Id); findErr != nil || persisted.GetString("store") != otherInventory.Id {
		t.Fatal("failed transfer changed the source item")
	}

	if err := playerview.TransferItem(app, playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: playerview.RoleGM,
		ItemID: sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: heroInventory.Id},
	}); err != nil {
		t.Fatal(err)
	}
	if moved, err := app.FindRecordById("inventory_items", sword.Id); err != nil || moved.GetString("store") != heroInventory.Id {
		t.Fatal("GM transfer did not move the item")
	}
}

func TestRevealLootAlsoBroadcastsGenericStoreUpdateWithAllHooks(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	if _, err := apis.NewRouter(app); err != nil {
		t.Fatal(err)
	}

	loot, err := playerview.PrepareLoot(app, playerview.LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: playerview.RoleGM, Name: "Pop-up cache",
	})
	if err != nil {
		t.Fatal(err)
	}
	if loot.GetBool("visible") {
		t.Fatal("prepared loot is visible before reveal")
	}
	hero := character(t, f, "Hero", f.player)
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)
	view, err := playerview.PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	for _, store := range view.Stores {
		if store.ID == loot.Id {
			t.Fatal("hidden loot appeared before reveal")
		}
	}

	client := subscriptions.NewDefaultClient()
	client.Subscribe("stores/*")
	app.SubscriptionsBroker().Register(client)
	t.Cleanup(func() {
		app.SubscriptionsBroker().Unregister(client.Id())
	})

	if _, err := playerview.RevealLoot(app, playerview.RevealRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: playerview.RoleGM, Loot: loot.Id,
	}); err != nil {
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
		if event.Record["id"] != loot.Id || event.Record["kind"] != "loot" || event.Record["visible"] != true || event.Record["game"] != f.game.Id {
			t.Fatalf("unexpected reveal event record: %+v", event.Record)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the realtime reveal event")
	}

	view, err = playerview.PlayerView(app, f.game.Id, f.player.Id)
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
		t.Fatal("revealed loot did not appear in the player view")
	}
}

func TestRevealLootDeliversGameScopedEventWithAllHooks(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	if _, err := apis.NewRouter(app); err != nil {
		t.Fatal(err)
	}
	loot, err := playerview.PrepareLoot(app, playerview.LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: playerview.RoleGM,
		Name: "Game scoped cache", Location: "Cave",
	})
	if err != nil {
		t.Fatal(err)
	}
	if loot.GetBool("visible") {
		t.Fatal("loot starts visible")
	}
	view, err := playerview.PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	for _, store := range view.Stores {
		if store.ID == loot.Id {
			t.Fatal("hidden loot was visible in the player view before reveal")
		}
	}

	client := subscriptions.NewDefaultClient()
	topic := playerview.LootRevealTopic(f.game.Id)
	client.Subscribe(topic)
	app.SubscriptionsBroker().Register(client)
	t.Cleanup(func() { app.SubscriptionsBroker().Unregister(client.Id()) })

	if _, err := playerview.RevealLoot(app, playerview.RevealRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: playerview.RoleGM, Loot: loot.Id,
	}); err != nil {
		t.Fatal(err)
	}

	select {
	case message := <-client.Channel():
		if message.Name != topic {
			t.Fatalf("reveal event name = %q, want %q", message.Name, topic)
		}
		var event struct {
			Type string `json:"type"`
			Game string `json:"game"`
			Loot struct {
				ID      string `json:"id"`
				Visible bool   `json:"visible"`
			} `json:"loot"`
		}
		if err := json.Unmarshal(message.Data, &event); err != nil {
			t.Fatal(err)
		}
		if event.Type != playerview.LootRevealedEventType || event.Game != f.game.Id {
			t.Fatalf("unexpected reveal envelope: %+v", event)
		}
		if event.Loot.ID != loot.Id || !event.Loot.Visible {
			t.Fatalf("unexpected reveal loot: %+v", event.Loot)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the game-scoped reveal event")
	}
}
