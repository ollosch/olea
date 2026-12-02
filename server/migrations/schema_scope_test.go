package migrations

import (
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
)

func TestFreshSchemaKeepsCoreCollectionsAndDropsWorldTables(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := app.RunAppMigrations(); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"dnd5e", "adnd2e", "ose"} {
		if _, err := app.FindFirstRecordByFilter("systems", "key = {:key}", map[string]any{"key": key}); err != nil {
			t.Errorf("system %q was not seeded: %v", key, err)
		}
	}

	for _, name := range []string{
		"campaigns", "entities", "relation_types", "relations", "mentions",
		"maps", "map_markers", "random_tables", "table_templates",
		"inventories", "stashes",
	} {
		if _, err := app.FindCollectionByNameOrId(name); err == nil {
			t.Errorf("removed collection %q still exists", name)
		}
	}

	var tables []string
	if err := app.DB().NewQuery("SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('entity_paths', 'entity_fts') ORDER BY name").Column(&tables); err != nil {
		t.Fatal(err)
	}
	if len(tables) != 0 {
		t.Errorf("removed raw tables still exist: %v", tables)
	}

	for _, name := range []string{"catalog", "stores", "inventory_items", "game_memberships", "spellbooks", "encounters", "combats"} {
		if _, err := app.FindCollectionByNameOrId(name); err != nil {
			t.Errorf("core collection %q is missing: %v", name, err)
		}
	}

	for _, check := range []struct {
		collection string
		field      string
		present    bool
	}{
		{"stores", "game", true},
		{"stores", "kind", true},
		{"stores", "name", true},
		{"stores", "location", true},
		{"stores", "notes", true},
		{"stores", "character", true},
		{"stores", "capacity", true},
		{"stores", "capacity_known", true},
		{"stores", "balances", true},
		{"stores", "visible", true},
		{"game_memberships", "game", true},
		{"game_memberships", "profile", true},
		{"game_memberships", "selected_character", true},
		{"characters", "dead", true},
		{"inventory_items", "store", true},
		{"inventory_items", "inventory", false},
		{"inventory_items", "stash", false},
		{"combats", "active_participant", true},
		{"games", "encounter_visible", true},
		{"games", "encounter_show_conditions", true},
		{"profiles", "accent", false},
	} {
		collection, err := app.FindCollectionByNameOrId(check.collection)
		if err != nil {
			t.Fatal(err)
		}
		exists := collection.Fields.GetByName(check.field) != nil
		if exists != check.present {
			t.Errorf("%s.%s present = %v, want %v", check.collection, check.field, exists, check.present)
		}
	}

	stores, _ := app.FindCollectionByNameOrId("stores")
	kind, ok := stores.Fields.GetByName("kind").(*core.SelectField)
	if !ok {
		t.Fatal("stores.kind is not a select field")
	}
	for _, want := range []string{"inventory", "stash", "loot"} {
		found := false
		for _, value := range kind.Values {
			if value == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("stores.kind is missing value %q: %v", want, kind.Values)
		}
	}

	for _, check := range []struct {
		collection string
		index      string
		present    bool
	}{
		{"stores", "idx_stores_inventory_character", true},
		{"game_memberships", "idx_game_memberships_player", true},
		{"inventory_items", "idx_inventory_items_store", true},
		{"inventory_items", "idx_inventory_items_inventory", false},
		{"inventory_items", "idx_inventory_items_stash", false},
	} {
		collection, err := app.FindCollectionByNameOrId(check.collection)
		if err != nil {
			t.Fatal(err)
		}
		exists := collectionHasIndex(collection, check.index)
		if exists != check.present {
			t.Errorf("%s index %q present = %v, want %v", check.collection, check.index, exists, check.present)
		}
	}

	if !relationField(t, stores, "game").CascadeDelete {
		t.Error("stores.game should cascade")
	}
	if !relationField(t, stores, "character").CascadeDelete {
		t.Error("stores.character should cascade")
	}
	items, _ := app.FindCollectionByNameOrId("inventory_items")
	storeField := relationField(t, items, "store")
	if !storeField.Required || !storeField.CascadeDelete {
		t.Error("inventory_items.store should be required and cascade")
	}
	memberships, _ := app.FindCollectionByNameOrId("game_memberships")
	if !relationField(t, memberships, "game").CascadeDelete {
		t.Error("game_memberships.game should cascade")
	}
	if !relationField(t, memberships, "profile").CascadeDelete {
		t.Error("game_memberships.profile should cascade")
	}
	combats, _ := app.FindCollectionByNameOrId("combats")
	if !relationField(t, combats, "encounter").CascadeDelete {
		t.Error("combats.encounter should cascade")
	}
	combatants, _ := app.FindCollectionByNameOrId("combatants")
	if !relationField(t, combatants, "combat").CascadeDelete {
		t.Error("combatants.combat should cascade")
	}
}

func relationField(t *testing.T, collection *core.Collection, name string) *core.RelationField {
	t.Helper()
	field, ok := collection.Fields.GetByName(name).(*core.RelationField)
	if !ok {
		t.Fatalf("%s.%s is not a relation field", collection.Name, name)
	}
	return field
}

func collectionHasIndex(collection *core.Collection, name string) bool {
	for _, index := range collection.Indexes {
		if strings.Contains(index, "INDEX `"+name+"`") {
			return true
		}
	}
	return false
}
