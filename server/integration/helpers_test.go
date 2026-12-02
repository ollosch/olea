package integration

import (
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"

	"olise/characterdeletion"
	"olise/currency"
	_ "olise/migrations"
	"olise/participation"
	"olise/stores"
)

// newTestApp registers every production hook that the handoff modules add. It
// intentionally does not use the per-package test helpers so that the tests
// exercise the same registration order as server/main.go.
func newTestApp(t *testing.T) core.App {
	t.Helper()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := app.RunAppMigrations(); err != nil {
		t.Fatal(err)
	}
	participation.RegisterHooks(app)
	stores.RegisterHooks(app)
	characterdeletion.RegisterHooks(app)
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
	return f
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

func character(t *testing.T, f *fixture, name string, owner *core.Record) *core.Record {
	t.Helper()
	fields := map[string]any{"name": name, "game": f.game.Id}
	if owner != nil {
		fields["owner"] = owner.Id
	}
	return makeRecord(t, f.app, "characters", fields)
}

func createStash(t *testing.T, app core.App, gameID, characterID, name string) (*core.Record, error) {
	t.Helper()
	return stores.CreateStash(app, gameID, characterID, name, "", "")
}

func createLoot(t *testing.T, app core.App, gameID, name string) (*core.Record, error) {
	t.Helper()
	return stores.CreateLoot(app, gameID, name, "", "")
}

func inventoryFor(t *testing.T, app core.App, characterID string) *core.Record {
	t.Helper()
	record, err := app.FindFirstRecordByFilter(
		"stores",
		"kind = 'inventory' && character = {:character}",
		dbx.Params{"character": characterID},
	)
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func addItem(t *testing.T, app core.App, storeID, containerID, name string, quantity int, isContainer bool) *core.Record {
	t.Helper()
	return makeRecord(t, app, "inventory_items", map[string]any{
		"store":        storeID,
		"container":    containerID,
		"name":         name,
		"quantity":     quantity,
		"is_container": isContainer,
	})
}

func setBalances(t *testing.T, app core.App, storeID string, balances map[string]int64) *core.Record {
	t.Helper()
	record, err := app.FindRecordById("stores", storeID)
	if err != nil {
		t.Fatal(err)
	}
	record.Set("balances", balances)
	if err := app.Save(record); err != nil {
		t.Fatalf("save balances: %v", err)
	}
	return record
}

func balancesOf(t *testing.T, app core.App, storeID string) map[string]int64 {
	t.Helper()
	record, err := app.FindRecordById("stores", storeID)
	if err != nil {
		t.Fatal(err)
	}
	balances, err := currency.Decode(record.Get("balances"))
	if err != nil {
		t.Fatal(err)
	}
	return balances
}

func membership(t *testing.T, app core.App, gameID, profileID string) *core.Record {
	t.Helper()
	record, err := app.FindFirstRecordByFilter(
		"game_memberships",
		"game = {:game} && profile = {:profile}",
		dbx.Params{"game": gameID, "profile": profileID},
	)
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func selectCharacter(t *testing.T, app core.App, gameID, profileID, characterID string) {
	t.Helper()
	if err := participation.SelectCharacter(app, gameID, profileID, characterID); err != nil {
		t.Fatal(err)
	}
}

func mustNotExist(t *testing.T, app core.App, collection, id string) {
	t.Helper()
	if _, err := app.FindRecordById(collection, id); err == nil {
		t.Fatalf("%s %s still exists", collection, id)
	}
}
