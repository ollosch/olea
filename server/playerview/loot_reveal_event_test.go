package playerview

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/tools/subscriptions"
)

type revealEventPayload struct {
	Type string `json:"type"`
	Game string `json:"game"`
	Loot struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Visible bool   `json:"visible"`
		Items   []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	} `json:"loot"`
}

func waitForRevealEvent(t *testing.T, client subscriptions.Client) revealEventPayload {
	t.Helper()
	select {
	case message := <-client.Channel():
		var event revealEventPayload
		if err := json.Unmarshal(message.Data, &event); err != nil {
			t.Fatalf("decode reveal event %q: %v", message.Name, err)
		}
		return event
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the reveal event")
		return revealEventPayload{}
	}
}

func assertNoMessage(t *testing.T, client subscriptions.Client, message string) {
	t.Helper()
	select {
	case got := <-client.Channel():
		t.Fatalf("%s: unexpected realtime message %q: %s", message, got.Name, got.Data)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestRevealEventWorksWithoutPriorHiddenLootVisibility(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	loot, err := PrepareLoot(app, LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Name: "Surprise cache", Location: "Cave",
	})
	if err != nil {
		t.Fatal(err)
	}
	gem := makeRecord(t, app, "inventory_items", map[string]any{"store": loot.Id, "name": "Gem", "quantity": 2})
	if _, err := apis.NewRouter(app); err != nil {
		t.Fatal(err)
	}

	// A Player without a selected Character cannot see hidden Loot in the view.
	view, err := PlayerView(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	for _, store := range view.Stores {
		if store.ID == loot.Id {
			t.Fatal("hidden loot appeared in the player view before the reveal event")
		}
	}

	client := subscriptions.NewDefaultClient()
	topic := LootRevealTopic(f.game.Id)
	client.Subscribe(topic)
	app.SubscriptionsBroker().Register(client)
	t.Cleanup(func() { app.SubscriptionsBroker().Unregister(client.Id()) })

	if _, err := RevealLoot(app, RevealRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Loot: loot.Id,
	}); err != nil {
		t.Fatal(err)
	}

	select {
	case message := <-client.Channel():
		if message.Name != topic {
			t.Fatalf("reveal event name = %q, want %q", message.Name, topic)
		}
		var event revealEventPayload
		if err := json.Unmarshal(message.Data, &event); err != nil {
			t.Fatal(err)
		}
		if event.Type != LootRevealedEventType || event.Game != f.game.Id {
			t.Fatalf("unexpected reveal event envelope: %+v", event)
		}
		if event.Loot.ID != loot.Id || event.Loot.Name != "Surprise cache" || !event.Loot.Visible {
			t.Fatalf("unexpected reveal event loot: %+v", event.Loot)
		}
		if len(event.Loot.Items) != 1 || event.Loot.Items[0].ID != gem.Id || event.Loot.Items[0].Name != "Gem" {
			t.Fatalf("reveal event missing loot contents: %+v", event.Loot.Items)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the game-scoped reveal event")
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
		t.Fatal("revealed loot is still absent from the player view")
	}
}

func TestRevealEventIsGameScopedAndIgnoresUnrelatedOrRepeatedChanges(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	loot, err := PrepareLoot(app, LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Name: "Game A cache",
	})
	if err != nil {
		t.Fatal(err)
	}
	genericLoot, err := PrepareLoot(app, LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Name: "Generic visible cache",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := apis.NewRouter(app); err != nil {
		t.Fatal(err)
	}

	clientA := subscriptions.NewDefaultClient()
	topicA := LootRevealTopic(f.game.Id)
	clientA.Subscribe(topicA)
	app.SubscriptionsBroker().Register(clientA)
	t.Cleanup(func() { app.SubscriptionsBroker().Unregister(clientA.Id()) })

	clientB := subscriptions.NewDefaultClient()
	clientB.Subscribe(LootRevealTopic(f.otherGame.Id))
	app.SubscriptionsBroker().Register(clientB)
	t.Cleanup(func() { app.SubscriptionsBroker().Unregister(clientB.Id()) })

	request := RevealRequest{Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Loot: loot.Id}
	if _, err := RevealLoot(app, request); err != nil {
		t.Fatal(err)
	}
	event := waitForRevealEvent(t, clientA)
	if event.Loot.ID != loot.Id || event.Game != f.game.Id {
		t.Fatalf("wrong game received reveal: %+v", event)
	}
	assertNoMessage(t, clientB, "another game received the reveal")

	// Unrelated Store updates must not produce a reveal event.
	f.shownLoot.Set("name", "Renamed displayed loot")
	if err := app.Save(f.shownLoot); err != nil {
		t.Fatal(err)
	}
	assertNoMessage(t, clientA, "unrelated store update produced a reveal event")

	// A future generic visible edit must not impersonate the reveal operation.
	genericLoot.Set("visible", true)
	if err := app.Save(genericLoot); err != nil {
		t.Fatal(err)
	}
	assertNoMessage(t, clientA, "generic visible store edit produced a reveal event")

	// Repeating reveal for already-visible Loot must not broadcast again.
	if _, err := RevealLoot(app, request); err != nil {
		t.Fatal(err)
	}
	assertNoMessage(t, clientA, "repeat reveal produced a second event")
}
