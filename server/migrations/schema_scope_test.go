package migrations

import (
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

	for _, name := range []string{"catalog", "inventories", "spellbooks", "encounters", "combats"} {
		if _, err := app.FindCollectionByNameOrId(name); err != nil {
			t.Errorf("core collection %q is missing: %v", name, err)
		}
	}

	for _, check := range []struct {
		collection string
		field      string
		present    bool
	}{
		{"inventories", "balances", true},
		{"stashes", "balances", true},
		{"combats", "active_participant", true},
		{"games", "encounter_visible", true},
		{"games", "encounter_show_conditions", true},
		{"inventories", "cp", false},
		{"inventories", "sp", false},
		{"inventories", "ep", false},
		{"inventories", "gp", false},
		{"inventories", "pp", false},
		{"stashes", "cp", false},
		{"stashes", "pp", false},
		{"profiles", "accent", false},
		{"inventories", "stash", false},
		{"stashes", "owner", false},
		{"stashes", "character", true},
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

	inventories, _ := app.FindCollectionByNameOrId("inventories")
	if !relationField(t, inventories, "game").CascadeDelete {
		t.Error("inventories.game should cascade")
	}
	items, _ := app.FindCollectionByNameOrId("inventory_items")
	inventoryField := relationField(t, items, "inventory")
	if inventoryField.Required || !inventoryField.CascadeDelete {
		t.Error("inventory_items.inventory should be optional and cascade")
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
