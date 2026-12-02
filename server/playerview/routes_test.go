package playerview

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"olise/transfers"
)

func routesServer(t *testing.T, app core.App) *httptest.Server {
	t.Helper()
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	RegisterRoutes(&core.ServeEvent{App: app, Router: router})
	handler, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func postJSON(t *testing.T, server *httptest.Server, path string, body any) (int, []byte) {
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

func TestRoutesExposeViewChoicesAndGMLootFlow(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	selectCharacter(t, f, f.selected.Id)
	server := routesServer(t, app)

	status, body := postJSON(t, server, "/api/olise/playerview/view", ViewRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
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
	if view.SelectedCharacter == nil || view.SelectedCharacter.ID != f.selected.Id {
		t.Fatalf("route view did not resolve the selection: %+v", view.SelectedCharacter)
	}

	status, body = postJSON(t, server, "/api/olise/playerview/choices", ViewRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
	})
	if status != http.StatusOK {
		t.Fatalf("choices status = %d: %s", status, body)
	}
	var choices TransferChoices
	if err := json.Unmarshal(body, &choices); err != nil {
		t.Fatal(err)
	}
	if choices.Inventory == nil || choices.Inventory.ID != f.inventory.Id || len(choices.Pairs) == 0 {
		t.Fatalf("route choices incomplete: %+v", choices)
	}

	status, body = postJSON(t, server, "/api/olise/playerview/transfers/item", ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.personal.Id},
	})
	if status != http.StatusNoContent {
		t.Fatalf("item transfer status = %d: %s", status, body)
	}

	status, _ = postJSON(t, server, "/api/olise/playerview/loot", LootRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RoleGM, Name: "Not allowed",
	})
	if status != http.StatusForbidden {
		t.Fatalf("non-GM loot status = %d", status)
	}

	status, body = postJSON(t, server, "/api/olise/playerview/loot", LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Name: "Route cache",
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

	status, _ = postJSON(t, server, "/api/olise/playerview/loot/reveal", RevealRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RoleGM, Loot: loot.ID,
	})
	if status != http.StatusForbidden {
		t.Fatalf("non-GM reveal status = %d", status)
	}
	status, body = postJSON(t, server, "/api/olise/playerview/loot/reveal", RevealRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Loot: loot.ID,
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
