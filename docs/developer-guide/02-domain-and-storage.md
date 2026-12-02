# 02 — Domain and storage

## Learning goals

Understand the collections, why catalog identity matters, how preparation differs from combat, and where database guarantees stop. Be able to predict what data a screen needs and what a deletion or reimport can affect.

## The short version

PocketBase collections act like typed tables with built-in IDs, CRUD and relation fields. Versioned migrations define the schema. `systems` identify rulesets; `games` select a system and have `characters`; catalog records contain imported system reference content. A `game_membership` joins a local Profile to a Game and may select one of that Player's Characters. Characters, spellbooks, prepared encounters and live combats refer to those collections. All belongings live in a single game-scoped `stores` collection whose `kind` is `inventory`, `stash` or `loot`; each `inventory_items` record belongs to one Store. The browser handles much of the presentation and game-system interpretation; server hooks and transactions protect selected invariants.

```text
systems ──< catalog (system, type, source, source_id)
   │              ▲              ▲
   └──< games      │              │
         ├──< game_memberships ──> characters (selected_character)
         ├──< characters ──< stores ──< inventory_items ──> catalog
         │      └──< spellbooks ──< spellbook_spells ──> catalog
         ├──< stores (party stashes and Loot)
         └──< encounters ──< encounter_creatures ──> catalog
                  └──< combats ──< combatants
```

Arrows are conceptual, not a complete schema diagram. Relations live on the child. The baseline migration is the schema definition; add a new migration for later changes.

## Main collections

| Collection | Meaning and important distinction | Where to read |
|---|---|---|
| `systems` | Stable `key` identifies built-in rules; a game has one system. | `20261031000000_initial_schema.go`, `src/lib/systems.ts` |
| `profiles` | Name, used for Game membership, GM assignment and character ownership. **Not a login.** | baseline migration |
| `games`, `characters` | A game groups a party and chooses a system; characters belong to one game, may have an owner profile and carry a `dead` flag. | baseline migration |
| `game_memberships` | One Player's membership in a Game; optional `selected_character` must be owned by that profile in the same Game. Unique per game/profile. | baseline migration; `server/participation` |
| `catalog` | Imported spell/item/creature, normalized fields plus original JSON, alternate description and notes. | baseline migration |
| `stores`, `inventory_items` | One unified game-scoped Store collection: `inventory` (exactly one per Character), `stash` (personal or party), or `loot`; optional location, Inventory-only capacity, balances, and Loot `visible`. Items belong to one Store and may have containers, quantities, weight and catalog references. | baseline migration; `server/stores`, `src/lib/stores.ts` |
| `spellbooks`, `spellbook_spells` | Named character collections; join record links a book to a catalog spell. | baseline migration |
| `encounters`, `encounter_creatures` | Reusable preparation group and creature/custom entries with quantity and notes. | baseline migration |
| `combats`, `combatants` | Live instances with independently stored HP, initiative, conditions, turn and active participant. | baseline migration; `src/lib/liveCombat.ts`, `src/lib/encounterOrder.ts` |

## Source identity versus record identity

The catalog has a unique index on `(system,type,source,source_id)` in the baseline migration. This tuple is the import identity. On reimport `server/catalogimport/import.go` finds the existing row and updates imported fields while retaining its PocketBase ID, `alternate_description` and `notes`. Those existing IDs are used by relationships, e.g. `spellbook_spells.spell` and `inventory_items.catalog_item`.

Same names are not reliable IDs. Two sources can contain the same name; the AD&D spell importer uses page IDs, whereas `dnd5eimport.ParseSpells` currently uses the source spell name as `SourceID`. A rename of a source-derived identifier can therefore produce a new identity unless the adapter has a migration strategy. Keep the whole backed-up data directory to retain IDs and user edits: reimporting into a fresh database will create fresh PocketBase IDs and will not reconstruct game data that references them.

`original_json` preserves source data beyond normalized fields. It is not necessarily a simple uniform schema: 5e JSON and AD&D wikitext/HTML are different shapes. `src/lib/systems.ts` and related helpers interpret it for catalog display, encounters and cards. Unknown systems deliberately fall back to neutral/manual behavior.

## Stores, balances and containment

Every Character receives exactly one Inventory automatically (`server/stores`); creatures do not. A Stash belongs either to one Character or to the party (`character` empty), and a Game may have several of each. Loot is GM-prepared for any purpose, starts hidden, and becomes visible to all Players when revealed. Location text is descriptive and does not determine visibility. Store kind cannot change, an Inventory cannot change Character, a Character cannot change Game, and a Game with Characters or Stores cannot change System. A Character's Inventory is created in the same transaction as the Character.

`inventory_items` belongs to one Store via `store`; containment is item-level through `container`, not a Store. `server/transfers/transfers.go` resolves both Stores, checks same-Game ownership, handles split quantities, moves a whole container's contents, and rejects container cycles. The plain `/api/olise/transfers/*` routes enforce these consistency rules; `server/playerview` adds role/access checks before calling the same transfer functions. Some validation also exists in the frontend helpers; do not assume every client-only rule is automatically server-enforced.

The authoritative balances are denomination-keyed JSON in `balances` on Stores. There are no legacy denomination columns. `currency.Decode` validates safe nonnegative integer balances; the registry in `server/currency/currency.go` says which denominations can change for a game system. UI labels/weight live in `src/lib/systems.ts` and `src/lib/currency.ts`, so the two registries must agree. AD&D/unknown systems have no verified currency rules; unknown is not the same as zero.

## Players, visibility and deletion

`game_memberships` records explicit Player membership in a Game. Selection is optional and limited to Characters the same Profile owns in that Game. The GM sees every Character, Store and Spellbook in the Game; a Player sees their own Characters, the selected Character's Inventory, personal Stashes and Spellbooks, plus party Stashes and revealed Loot even without a selection. `server/playerview` applies these filters and offers player transfers only between the selected Inventory and an accessible Store; the GM may transfer between any two Stores in the Game. This is application behavior, not confidentiality.

`server/participation` validates ownership and clears selections when a Character changes owner or is deleted. Marking a Character dead only sets its `dead` flag. `server/characterdeletion` previews the belongings in the Inventory and personal Stashes, then atomically moves them to existing or newly created hidden Loot, or explicitly discards them; the Character's Inventory and personal Stashes are removed while party Stashes remain. Direct Character deletion requests are blocked in favour of these routes.

## Preparation is not live combat

An `encounter_creatures` record says, for example, “three of this creature with these notes.” Starting combat creates a `combats` record and individual `combatants`, copying names and initial notes. Live changes do not modify the preparation entry. Character participants are added separately. The current client flow is a series of requests with attempted cleanup on failure, not a single server transaction.

Order uses `src/lib/encounterOrder.ts` and capabilities in `src/lib/systems.ts`: 5e sorts initiative descending, while AD&D/unknown systems have manual ordering. `active_participant` is stored independently of the visible index so reordering does not automatically change whose turn it is. Player display settings are on `games`; these are UI filtering, not server-enforced confidentiality.

## Schema and lifecycle caveats

The baseline migration defines cascade deletion for owned relations, including encounters and combat. Future schema changes should use a new migration; do not edit the baseline after data exists. `setPublicRules` in the baseline gives public CRUD rules to many collections: that is an intentional trusted-LAN assumption, not user authorization.

An index can enforce uniqueness or speed lookup, but the schema does not necessarily enforce every business rule. For example, UI code checks for an active combat in the game before starting; the separate check and create are not an atomic global uniqueness guarantee. Likewise, don't assume form validation protects a custom endpoint or direct collection API.

## Checkpoint

You import a spell, add it to a spellbook, edit its alternate description, then reimport the same source identity. What must remain stable?

**Suggested answer:** The existing catalog row's PocketBase ID, the `spellbook_spells` reference, and the alternate description; imported source fields can be updated. This follows the identity lookup and explicit preservation in `catalogimport.Import`. A backup of the full database remains essential.

Next: [03 — Boot and requests](03-boot-and-requests.md).
