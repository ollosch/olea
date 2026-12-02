package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Baseline schema for the mechanics-only app. Pre-release migrations were
// squashed here; add new migrations from this point forward.
func init() {
	m.Register(func(app core.App) error {
		systems := core.NewBaseCollection("systems")
		systems.Fields.Add(&core.TextField{Name: "key", Required: true, Max: 64})
		systems.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 120})
		systems.ListRule = types.Pointer("") // Publicly listable
		systems.ViewRule = types.Pointer("") // Publicly viewable
		systems.AddIndex("idx_systems_key", true, "key", "")
		if err := app.Save(systems); err != nil {
			return err
		}

		profiles := core.NewBaseCollection("profiles")
		profiles.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 120})
		setPublicRules(profiles)
		if err := app.Save(profiles); err != nil {
			return err
		}

		games := core.NewBaseCollection("games")
		games.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 160})
		games.Fields.Add(&core.RelationField{Name: "system", Required: true, MaxSelect: 1, CollectionId: systems.Id})
		games.Fields.Add(&core.RelationField{Name: "gm_profile", MaxSelect: 1, CollectionId: profiles.Id})
		for _, name := range []string{"encounter_visible", "encounter_show_initiative", "encounter_show_enemy_names", "encounter_show_hp", "encounter_show_conditions"} {
			games.Fields.Add(&core.BoolField{Name: name})
		}
		setPublicRules(games)
		if err := app.Save(games); err != nil {
			return err
		}

		characters := core.NewBaseCollection("characters")
		characters.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 160})
		characters.Fields.Add(&core.RelationField{Name: "game", Required: true, MaxSelect: 1, CollectionId: games.Id, CascadeDelete: true})
		characters.Fields.Add(&core.RelationField{Name: "owner", MaxSelect: 1, CollectionId: profiles.Id})
		characters.Fields.Add(&core.BoolField{Name: "dead"})
		setPublicRules(characters)
		if err := app.Save(characters); err != nil {
			return err
		}

		memberships := core.NewBaseCollection("game_memberships")
		memberships.Fields.Add(&core.RelationField{Name: "game", Required: true, MaxSelect: 1, CollectionId: games.Id, CascadeDelete: true})
		memberships.Fields.Add(&core.RelationField{Name: "profile", Required: true, MaxSelect: 1, CollectionId: profiles.Id, CascadeDelete: true})
		memberships.Fields.Add(&core.RelationField{Name: "selected_character", MaxSelect: 1, CollectionId: characters.Id})
		memberships.AddIndex("idx_game_memberships_player", true, "game,profile", "")
		setPublicRules(memberships)
		if err := app.Save(memberships); err != nil {
			return err
		}

		/**
		 * level and challenge_rating are text, not numbers, because values include things like "0"/"cantrip" and "1/2"
		 */
		catalog := core.NewBaseCollection("catalog")
		catalog.Fields.Add(&core.RelationField{Name: "system", Required: true, MaxSelect: 1, CollectionId: systems.Id})
		catalog.Fields.Add(&core.SelectField{Name: "type", Required: true, MaxSelect: 1, Values: []string{"item", "spell", "creature"}})
		catalog.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 255})
		// Spells
		catalog.Fields.Add(&core.TextField{Name: "level", Max: 40})
		catalog.Fields.Add(&core.TextField{Name: "school", Max: 80})
		catalog.Fields.Add(&core.TextField{Name: "sphere", Max: 1000}) // AD&D 2e
		// Creatures
		catalog.Fields.Add(&core.TextField{Name: "creature_type", Max: 120})
		catalog.Fields.Add(&core.TextField{Name: "challenge_rating", Max: 40})
		catalog.Fields.Add(&core.NumberField{Name: "hp_average"})
		catalog.Fields.Add(&core.TextField{Name: "hp_formula", Max: 120})
		catalog.Fields.Add(&core.NumberField{Name: "dexterity"})
		catalog.Fields.Add(&core.JSONField{Name: "actions_json"})
		// Items
		catalog.Fields.Add(&core.JSONField{Name: "item_type"})
		catalog.Fields.Add(&core.JSONField{Name: "item_weight"})
		catalog.Fields.Add(&core.JSONField{Name: "item_value"})
		catalog.Fields.Add(&core.TextField{Name: "rarity", Max: 120})
		// Global
		catalog.Fields.Add(&core.TextField{Name: "alternate_description", Max: 100000})
		catalog.Fields.Add(&core.TextField{Name: "notes", Max: 100000})
		catalog.Fields.Add(&core.JSONField{Name: "original_json", Required: true})
		// Source
		catalog.Fields.Add(&core.TextField{Name: "source", Required: true, Max: 120}) // The import source/site/document (ADND-WIKI, MM, etc.)
		catalog.Fields.Add(&core.TextField{Name: "source_id", Required: true, Max: 200}) // The stable identity within that source
		catalog.Fields.Add(&core.TextField{Name: "book_source", Max: 1000}) // Mainly AD&D 2e
		catalog.AddIndex("idx_catalog_identity", true, "system,type,source,source_id", "")
		setPublicRules(catalog)
		if err := app.Save(catalog); err != nil {
			return err
		}

		stores := core.NewBaseCollection("stores")
		stores.Fields.Add(&core.RelationField{Name: "game", Required: true, MaxSelect: 1, CollectionId: games.Id, CascadeDelete: true})
		stores.Fields.Add(&core.SelectField{Name: "kind", Required: true, MaxSelect: 1, Values: []string{"inventory", "stash", "loot"}})
		stores.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 160})
		stores.Fields.Add(&core.TextField{Name: "location", Max: 500})
		stores.Fields.Add(&core.TextField{Name: "notes", Max: 100000})
		stores.Fields.Add(&core.RelationField{Name: "character", MaxSelect: 1, CollectionId: characters.Id, CascadeDelete: true})
		stores.Fields.Add(&core.NumberField{Name: "capacity", Min: pointer(0.0)})
		stores.Fields.Add(&core.BoolField{Name: "capacity_known"})
		stores.Fields.Add(&core.JSONField{Name: "balances"})
		stores.Fields.Add(&core.BoolField{Name: "visible"})
		stores.AddIndex("idx_stores_inventory_character", true, "character", "kind = 'inventory'")
		setPublicRules(stores)
		if err := app.Save(stores); err != nil {
			return err
		}

		items := core.NewBaseCollection("inventory_items")
		items.Fields.Add(&core.RelationField{Name: "store", Required: true, MaxSelect: 1, CollectionId: stores.Id, CascadeDelete: true})
		items.Fields.Add(&core.RelationField{Name: "catalog_item", MaxSelect: 1, CollectionId: catalog.Id})
		items.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 240})
		items.Fields.Add(&core.NumberField{Name: "quantity", Required: true, OnlyInt: true, Min: types.Pointer[float64](1)})
		items.Fields.Add(&core.NumberField{Name: "weight", Min: types.Pointer[float64](0)})
		items.Fields.Add(&core.BoolField{Name: "weight_known"})
		items.Fields.Add(&core.TextField{Name: "notes", Max: 100000})
		items.Fields.Add(&core.BoolField{Name: "is_container"})
		items.AddIndex("idx_inventory_items_store", false, "store", "")
		setPublicRules(items)
		if err := app.Save(items); err != nil {
			return err
		}
		items.Fields.Add(&core.RelationField{Name: "container", MaxSelect: 1, CollectionId: items.Id})
		if err := app.Save(items); err != nil {
			return err
		}

		spellbooks := core.NewBaseCollection("spellbooks")
		spellbooks.Fields.Add(&core.RelationField{Name: "character", Required: true, MaxSelect: 1, CollectionId: characters.Id, CascadeDelete: true})
		spellbooks.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 160})
		spellbooks.AddIndex("idx_spellbooks_character", false, "character", "")
		setPublicRules(spellbooks)
		if err := app.Save(spellbooks); err != nil {
			return err
		}

		spellbookSpells := core.NewBaseCollection("spellbook_spells")
		spellbookSpells.Fields.Add(&core.RelationField{Name: "spellbook", Required: true, MaxSelect: 1, CollectionId: spellbooks.Id, CascadeDelete: true})
		spellbookSpells.Fields.Add(&core.RelationField{Name: "spell", Required: true, MaxSelect: 1, CollectionId: catalog.Id})
		spellbookSpells.AddIndex("idx_spellbook_spell_identity", true, "spellbook,spell", "")
		setPublicRules(spellbookSpells)
		if err := app.Save(spellbookSpells); err != nil {
			return err
		}

		encounters := core.NewBaseCollection("encounters")
		encounters.Fields.Add(&core.RelationField{Name: "game", Required: true, MaxSelect: 1, CollectionId: games.Id, CascadeDelete: true})
		encounters.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 160})
		encounters.AddIndex("idx_encounters_game", false, "game", "")
		setPublicRules(encounters)
		if err := app.Save(encounters); err != nil {
			return err
		}

		encounterCreatures := core.NewBaseCollection("encounter_creatures")
		encounterCreatures.Fields.Add(&core.RelationField{Name: "encounter", Required: true, MaxSelect: 1, CollectionId: encounters.Id, CascadeDelete: true})
		encounterCreatures.Fields.Add(&core.RelationField{Name: "creature", MaxSelect: 1, CollectionId: catalog.Id})
		encounterCreatures.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 255})
		encounterCreatures.Fields.Add(&core.NumberField{Name: "quantity", Required: true, OnlyInt: true, Min: pointer(1.0), Max: pointer(100.0)})
		encounterCreatures.Fields.Add(&core.TextField{Name: "notes", Max: 100000})
		encounterCreatures.Fields.Add(&core.BoolField{Name: "custom"})
		encounterCreatures.AddIndex("idx_encounter_creatures_encounter", false, "encounter", "")
		setPublicRules(encounterCreatures)
		if err := app.Save(encounterCreatures); err != nil {
			return err
		}

		combats := core.NewBaseCollection("combats")
		combats.Fields.Add(&core.RelationField{Name: "encounter", Required: true, MaxSelect: 1, CollectionId: encounters.Id, CascadeDelete: true})
		combats.Fields.Add(&core.BoolField{Name: "active"})
		combats.Fields.Add(&core.NumberField{Name: "round", OnlyInt: true, Min: pointer(1.0)})
		combats.Fields.Add(&core.NumberField{Name: "turn", OnlyInt: true, Min: pointer(0.0)})
		combats.Fields.Add(&core.TextField{Name: "tie_order", Max: 100000})
		combats.Fields.Add(&core.TextField{Name: "name", Max: 160})
		combats.Fields.Add(&core.TextField{Name: "active_participant", Max: 15})
		for _, name := range []string{"visible", "show_initiative", "show_enemy_names", "show_hp", "show_conditions"} {
			combats.Fields.Add(&core.BoolField{Name: name})
		}
		combats.AddIndex("idx_combats_encounter_active", false, "encounter", "active = 1")
		setPublicRules(combats)
		if err := app.Save(combats); err != nil {
			return err
		}

		combatants := core.NewBaseCollection("combatants")
		combatants.Fields.Add(&core.RelationField{Name: "combat", Required: true, MaxSelect: 1, CollectionId: combats.Id, CascadeDelete: true})
		combatants.Fields.Add(&core.RelationField{Name: "character", MaxSelect: 1, CollectionId: characters.Id})
		combatants.Fields.Add(&core.RelationField{Name: "prepared", MaxSelect: 1, CollectionId: encounterCreatures.Id})
		combatants.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 255})
		combatants.Fields.Add(&core.BoolField{Name: "enemy"})
		combatants.Fields.Add(&core.NumberField{Name: "current_hp", Min: pointer(0.0)})
		combatants.Fields.Add(&core.NumberField{Name: "max_hp", Min: pointer(0.0)})
		combatants.Fields.Add(&core.BoolField{Name: "hp_known"})
		combatants.Fields.Add(&core.TextField{Name: "hp_formula", Max: 120})
		combatants.Fields.Add(&core.NumberField{Name: "dexterity_modifier", Min: pointer(-10.0), Max: pointer(10.0)})
		combatants.Fields.Add(&core.BoolField{Name: "dexterity_known"})
		combatants.Fields.Add(&core.NumberField{Name: "initiative"})
		combatants.Fields.Add(&core.BoolField{Name: "initiative_known"})
		combatants.Fields.Add(&core.NumberField{Name: "initiative_modifier"})
		combatants.Fields.Add(&core.BoolField{Name: "initiative_modifier_override"})
		combatants.Fields.Add(&core.TextField{Name: "conditions", Max: 10000})
		combatants.Fields.Add(&core.TextField{Name: "notes", Max: 100000})
		combatants.Fields.Add(&core.NumberField{Name: "sort_order", OnlyInt: true, Min: pointer(0.0)})
		combatants.AddIndex("idx_combatants_combat", false, "combat", "")
		setPublicRules(combatants)
		if err := app.Save(combatants); err != nil {
			return err
		}

		for _, seed := range []struct {
			key  string
			name string
		}{
			{key: "dnd5e", name: "D&D 5e"},
			{key: "adnd2e", name: "AD&D 2e"},
			{key: "ose", name: "OSE"},
		} {
			systemRecord := core.NewRecord(systems)
			systemRecord.Set("key", seed.key)
			systemRecord.Set("name", seed.name)
			if err := app.Save(systemRecord); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		for _, name := range []string{
			"combatants", "combats", "encounter_creatures", "encounters",
			"spellbook_spells", "spellbooks", "inventory_items", "stores",
			"catalog", "game_memberships", "characters", "games", "profiles", "systems",
		} {
			collection, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			if err := app.Delete(collection); err != nil {
				return err
			}
		}
		return nil
	})
}

func setPublicRules(collection *core.Collection) {
	collection.ListRule = types.Pointer("")
	collection.ViewRule = types.Pointer("")
	collection.CreateRule = types.Pointer("")
	collection.UpdateRule = types.Pointer("")
	collection.DeleteRule = types.Pointer("")
}

func pointer(value float64) *float64 { return &value }
