package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"olise/characterdeletion"
	"olise/playerview"
	"olise/transfers"
	"olise/transport"
)

func transportServer(t *testing.T, app core.App) *httptest.Server {
	t.Helper()
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	transport.RegisterRoutes(&core.ServeEvent{App: app, Router: router})
	handler, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func postTransportJSON(t *testing.T, server *httptest.Server, path string, body any) (int, []byte) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(server.URL+path, "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var buffer bytes.Buffer
	if _, err := buffer.ReadFrom(response.Body); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, buffer.Bytes()
}

func TestTransportRoutesExposeViewChoicesAndGMLootFlow(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	hero := character(t, f, "Hero", f.player)
	inventory := inventoryFor(t, app, hero.Id)
	personal, err := createStash(t, app, f.game.Id, hero.Id, "Hero stash")
	if err != nil {
		t.Fatal(err)
	}
	sword := addItem(t, app, inventory.Id, "", "Sword", 1, false)
	selectCharacter(t, app, f.game.Id, f.player.Id, hero.Id)
	server := transportServer(t, app)

	status, body := postTransportJSON(t, server, "/api/olise/playerview/view", transport.ViewRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
	})
	if status != http.StatusOK {
		t.Fatalf("view status = %d: %s", status, body)
	}
	var view struct {
		SelectedCharacter *struct {
			ID string `json:"id"`
		} `json:"selectedCharacter"`
	}
	if err := json.Unmarshal(body, &view); err != nil {
		t.Fatal(err)
	}
	if view.SelectedCharacter == nil || view.SelectedCharacter.ID != hero.Id {
		t.Fatalf("route view did not resolve the selection: %+v", view.SelectedCharacter)
	}

	status, body = postTransportJSON(t, server, "/api/olise/playerview/choices", transport.ViewRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
	})
	if status != http.StatusOK {
		t.Fatalf("choices status = %d: %s", status, body)
	}
	var choices playerview.TransferChoices
	if err := json.Unmarshal(body, &choices); err != nil {
		t.Fatal(err)
	}
	if choices.Inventory == nil || choices.Inventory.ID != inventory.Id || len(choices.Pairs) == 0 {
		t.Fatalf("route choices incomplete: %+v", choices)
	}

	status, body = postTransportJSON(t, server, "/api/olise/playerview/transfers/item", playerview.ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RolePlayer,
		ItemID: sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: personal.Id},
	})
	if status != http.StatusNoContent {
		t.Fatalf("item transfer status = %d: %s", status, body)
	}

	status, _ = postTransportJSON(t, server, "/api/olise/playerview/loot", playerview.LootRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RoleGM, Name: "Not allowed",
	})
	if status != http.StatusForbidden {
		t.Fatalf("non-GM loot status = %d", status)
	}

	status, body = postTransportJSON(t, server, "/api/olise/playerview/loot", playerview.LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: playerview.RoleGM, Name: "Route cache",
	})
	if status != http.StatusOK {
		t.Fatalf("loot status = %d: %s", status, body)
	}
	var loot struct {
		ID      string `json:"id"`
		Visible bool   `json:"visible"`
	}
	if err := json.Unmarshal(body, &loot); err != nil {
		t.Fatal(err)
	}
	if loot.ID == "" || loot.Visible {
		t.Fatalf("prepared loot = %+v", loot)
	}

	status, _ = postTransportJSON(t, server, "/api/olise/playerview/loot/reveal", playerview.RevealRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: playerview.RoleGM, Loot: loot.ID,
	})
	if status != http.StatusForbidden {
		t.Fatalf("non-GM reveal status = %d", status)
	}
	status, body = postTransportJSON(t, server, "/api/olise/playerview/loot/reveal", playerview.RevealRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: playerview.RoleGM, Loot: loot.ID,
	})
	if status != http.StatusOK {
		t.Fatalf("reveal status = %d: %s", status, body)
	}
	if err := json.Unmarshal(body, &loot); err != nil {
		t.Fatal(err)
	}
	if !loot.Visible {
		t.Fatal("route reveal did not make loot visible")
	}
}

func TestTransportParticipationAndCharacterDeletionRoutes(t *testing.T) {
	app := newTestApp(t)
	f := newFixture(t, app)
	server := transportServer(t, app)

	newcomer := makeRecord(t, app, "profiles", map[string]any{"name": "Newcomer"})
	status, body := postTransportJSON(t, server, "/api/olise/participation/join", transport.JoinRequest{
		Game: f.game.Id, Profile: newcomer.Id,
	})
	if status != http.StatusOK {
		t.Fatalf("join status = %d: %s", status, body)
	}

	hero := character(t, f, "Hero", newcomer)
	status, body = postTransportJSON(t, server, "/api/olise/participation/select", transport.SelectRequest{
		Game: f.game.Id, Profile: newcomer.Id, Character: hero.Id,
	})
	if status != http.StatusNoContent {
		t.Fatalf("select status = %d: %s", status, body)
	}

	status, body = postTransportJSON(t, server, "/api/olise/character-deletion/preview", characterdeletion.PreviewRequest{
		Game: f.game.Id, GM: f.gm.Id, Character: hero.Id,
	})
	if status != http.StatusOK {
		t.Fatalf("preview status = %d: %s", status, body)
	}

	status, body = postTransportJSON(t, server, "/api/olise/character-deletion/delete", characterdeletion.DeleteRequest{
		Game: f.game.Id, GM: f.gm.Id, Character: hero.Id,
	})
	if status != http.StatusOK {
		t.Fatalf("delete status = %d: %s", status, body)
	}
}
