package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"olise/participation"
)

// TestDirectStoreChangeCannotSplitNestedContainers covers a gap in
// stores.validateItem: the container/store invariant is only checked when the
// container field changes, so a plain record PATCH can move either side of a
// nested pair to another store. The transfer routes enforce this, but the
// public inventory_items collection endpoint bypasses them.
func TestDirectStoreChangeCannotSplitNestedContainers(t *testing.T) {
	for _, test := range []struct {
		name      string
		moveItem  func(bag, token string) string
		checkItem func(bag, token string) string
	}{
		{
			name:      "move nested child away from its container",
			moveItem:  func(_, token string) string { return token },
			checkItem: func(_, token string) string { return token },
		},
		{
			name:      "move container away from its contents",
			moveItem:  func(bag, _ string) string { return bag },
			checkItem: func(bag, _ string) string { return bag },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := newTestApp(t)
			f := newFixture(t, app)
			hero := character(t, f, "Hero", f.player)
			inventory := inventoryFor(t, app, hero.Id)
			party, err := createStash(t, app, f.game.Id, "", "Party")
			if err != nil {
				t.Fatal(err)
			}
			bag := addItem(t, app, inventory.Id, "", "Bag", 1, true)
			token := addItem(t, app, inventory.Id, bag.Id, "Token", 1, false)

			server := apiServer(t, app)
			movedID := test.moveItem(bag.Id, token.Id)
			status := patchJSON(t, server.URL+"/api/collections/inventory_items/records/"+movedID, map[string]any{
				"store": party.Id,
			})
			if status != http.StatusBadRequest {
				t.Fatalf("direct cross-store update status = %d, want 400", status)
			}

			checkedID := test.checkItem(bag.Id, token.Id)
			record, err := app.FindRecordById("inventory_items", checkedID)
			if err != nil {
				t.Fatal(err)
			}
			if record.GetString("store") != inventory.Id {
				t.Fatalf("rejected update moved item %s to %q", checkedID, record.GetString("store"))
			}
			child, err := app.FindRecordById("inventory_items", token.Id)
			if err != nil {
				t.Fatal(err)
			}
			if child.GetString("container") != bag.Id || child.GetString("store") != inventory.Id {
				t.Fatalf("nested pair changed after rejected update: child store=%q container=%q", child.GetString("store"), child.GetString("container"))
			}
		})
	}
}

// TestCrossSystemCharacterMoveMustBeRejected covers the interaction between
// stores.moveCharacterStores and stores.validateItem: moving a Character to a
// Game with a different System is accepted, but its catalog-linked items keep
// the old System and can no longer be transferred, saved or preserved to Loot.
func TestCrossSystemCharacterMoveMustBeRejected(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	adnd, err := app.FindFirstRecordByFilter("systems", "key = 'adnd2e'")
	if err != nil {
		t.Fatal(err)
	}
	otherSystemGame := makeRecord(t, app, "games", map[string]any{
		"name": "AD&D game", "system": adnd.Id, "gm_profile": f.gm.Id,
	})
	if _, err := participation.Join(app, otherSystemGame.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}

	catalogItem := makeRecord(t, app, "catalog", map[string]any{
		"system": f.system.Id, "type": "item", "source": "TEST", "source_id": "sword",
		"name": "Sword", "original_json": map[string]any{"name": "Sword"},
	})
	hero := character(t, f, "Hero", f.player)
	inventory := inventoryFor(t, app, hero.Id)
	item := addItem(t, app, inventory.Id, "", "Sword", 1, false)
	item.Set("catalog_item", catalogItem.Id)
	if err := app.Save(item); err != nil {
		t.Fatal(err)
	}

	hero.Set("game", otherSystemGame.Id)
	if err := app.Save(hero); err == nil {
		t.Fatalf("character moved from a dnd5e Game to an adnd2e Game, leaving catalog item %s tied to dnd5e", item.Id)
	}
}

func apiServer(t *testing.T, app core.App) *httptest.Server {
	t.Helper()
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func patchJSON(t *testing.T, url string, body any) int {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPatch, url, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return response.StatusCode
}
