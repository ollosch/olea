package migrations

import (
	"testing"

	"github.com/pocketbase/pocketbase"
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
}
