package playerview

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/routine"
	"github.com/pocketbase/pocketbase/tools/subscriptions"
)

const LootRevealedEventType = "loot.revealed"

// LootRevealTopic is the game-scoped realtime topic for automatic Loot popups.
// Clients subscribe to this topic through the normal PocketBase realtime API;
// PocketBase permits arbitrary subscription topics in addition to collection topics.
func LootRevealTopic(gameID string) string {
	return "olise:game:" + gameID + ":loot-reveal"
}

type LootRevealEvent struct {
	Type string    `json:"type"`
	Game string    `json:"game"`
	Loot StoreView `json:"loot"`
}

type LootRequest struct {
	Game     string `json:"game"`
	Profile  string `json:"profile"`
	Role     string `json:"role"`
	Name     string `json:"name"`
	Location string `json:"location"`
	Notes    string `json:"notes"`
}

type RevealRequest struct {
	Game    string `json:"game"`
	Profile string `json:"profile"`
	Role    string `json:"role"`
	Loot    string `json:"loot"`
}

func PrepareLoot(app core.App, request LootRequest) (*core.Record, error) {
	a, err := authorize(app, request.Game, request.Profile, request.Role)
	if err != nil {
		return nil, err
	}
	if !a.gm {
		return nil, ErrNotGM
	}
	if request.Name == "" {
		return nil, fmt.Errorf("%w: loot needs a name", ErrInvalid)
	}
	collection, err := app.FindCollectionByNameOrId("stores")
	if err != nil {
		return nil, err
	}
	loot := core.NewRecord(collection)
	loot.Set("game", request.Game)
	loot.Set("kind", "loot")
	loot.Set("name", request.Name)
	loot.Set("location", request.Location)
	loot.Set("notes", request.Notes)
	loot.Set("visible", false)
	if err := app.Save(loot); err != nil {
		return nil, err
	}
	return loot, nil
}

// RevealLoot flips a hidden Loot Store to visible and, after the transaction
// commits, broadcasts a dedicated game-scoped "loot.revealed" event. The
// generic "stores" update remains available for refreshing views but is not the
// popup trigger, so unrelated Store edits cannot cause false popups. This is a
// trusted-LAN display rule, not a confidentiality boundary.
func RevealLoot(app core.App, request RevealRequest) (*core.Record, error) {
	var revealed *core.Record
	transitioned := false
	err := app.RunInTransaction(func(tx core.App) error {
		a, err := authorize(tx, request.Game, request.Profile, request.Role)
		if err != nil {
			return err
		}
		if !a.gm {
			return ErrNotGM
		}
		loot, err := tx.FindRecordById("stores", request.Loot)
		if err != nil {
			return fmt.Errorf("%w: loot not found", ErrInvalid)
		}
		if loot.GetString("game") != request.Game {
			return fmt.Errorf("%w: loot belongs to another game", ErrInvalid)
		}
		if loot.GetString("kind") != "loot" {
			return fmt.Errorf("%w: only loot can be revealed", ErrInvalid)
		}
		if loot.GetBool("visible") {
			revealed = loot
			return nil
		}
		loot.Set("visible", true)
		if err := tx.Save(loot); err != nil {
			return err
		}
		revealed = loot
		transitioned = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if transitioned {
		if err := broadcastLootReveal(app, request.Game, revealed); err != nil {
			app.Logger().Warn(
				"Failed to broadcast loot reveal event",
				slog.String("game", request.Game),
				slog.String("loot", revealed.Id),
				slog.String("error", err.Error()),
			)
		}
	}
	return revealed, nil
}

func broadcastLootReveal(app core.App, gameID string, loot *core.Record) error {
	store, err := makeStoreView(app, loot)
	if err != nil {
		return err
	}
	data, err := json.Marshal(LootRevealEvent{
		Type: LootRevealedEventType,
		Game: gameID,
		Loot: store,
	})
	if err != nil {
		return err
	}
	topic := LootRevealTopic(gameID)
	for _, client := range app.SubscriptionsBroker().Clients() {
		client := client
		for subscription := range client.Subscriptions() {
			if subscription != topic && !strings.HasPrefix(subscription, topic+"?") {
				continue
			}
			message := subscriptions.Message{Name: subscription, Data: data}
			routine.FireAndForget(func() {
				client.Send(message)
			})
		}
	}
	return nil
}
