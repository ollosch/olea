package playerview

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/tools/subscriptions"
)

func TestRevealBroadcastsOnlyTheHiddenToVisibleTransition(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	if _, err := apis.NewRouter(app); err != nil {
		t.Fatal(err)
	}
	loot, err := PrepareLoot(app, LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Name: "One-time popup",
	})
	if err != nil {
		t.Fatal(err)
	}

	client := subscriptions.NewDefaultClient()
	client.Subscribe("stores/*")
	app.SubscriptionsBroker().Register(client)
	t.Cleanup(func() {
		app.SubscriptionsBroker().Unregister(client.Id())
	})

	request := RevealRequest{Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Loot: loot.Id}
	if _, err := RevealLoot(app, request); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-client.Channel():
		var event struct {
			Action string         `json:"action"`
			Record map[string]any `json:"record"`
		}
		if err := json.Unmarshal(message.Data, &event); err != nil {
			t.Fatal(err)
		}
		if event.Action != "update" || event.Record["id"] != loot.Id || event.Record["visible"] != true {
			t.Fatalf("unexpected first reveal event: %+v", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the first reveal event")
	}

	if _, err := RevealLoot(app, request); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-client.Channel():
		t.Fatalf("revealing already-visible loot broadcast another event: %s", message.Data)
	case <-time.After(200 * time.Millisecond):
	}
}
