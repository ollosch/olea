# Olise reference

> Read this before exploring the repository. It exists so subagents do not re-analyse the whole app for every task. Verify specific files when a task depends on them, but start here.

## Current state

- Olise is a mechanics companion: catalog (items, spells, creatures), Game membership and selected Characters, unified belongings Stores (Inventories, Stashes, Loot), spellbooks, encounters and live combat/Turn Tracker.
- Players join a Game through a local Profile and may have a Character selected; the GM assigns/reassigns Characters, marks them dead, and deletes them through the safe deletion routes. Explicit Game membership, selected-Character views and Loot visibility are application behavior, not access control.
- All belongings live in one game-scoped `stores` collection; `inventory_items` belongs to exactly one Store. Inventory, Stash and Loot are Store kinds, not separate collections.
- The world/notes layer was removed: no Obsidian vault import, entities, relations, mentions, maps, assets, FTS, closure paths, world snapshot or random tables.
- Backend and domain logic for the remaining features are implemented and tested.
- The previous Vue UI and its browser tests were deliberately removed in commit `dbe7c65`. Do **not** restore them. `src/App.vue` is a placeholder; the next UI is built from a clean slate for the reduced scope.
- `data/` holds user-supplied source JSON for catalog imports and is Git-ignored. Keep it until the final catalog import is verified; runtime data can then be recreated from it.
- `pb_data/` is disposable. Delete it to start from a fresh schema.
- Obsidian remains the notes tool. Future integration is one-way: deep links to open an encounter in Olise, and an embeddable Turn Tracker view. Do not add vault import, note storage or two-way sync.

## Runtime and layout

- Go executable embeds PocketBase and the built frontend.
- PocketBase provides SQLite storage, file storage, realtime subscriptions, admin UI and migrations.
- Trusted-LAN app: collection rules are public; there is no authentication and no game-level authorization. Do not treat UI hiding as security.
- Default data directory is the OS user config folder; `--dir` overrides it.

Repository layout:

```text
server/
  main.go                 PocketBase bootstrap, record hooks, CLI commands; mounts transport routes
  transport/              HTTP request binding and custom route registration
  migrations/             Versioned PocketBase and raw SQL migrations
  catalogimport/          Source-neutral catalog import
  dnd5eimport/            5e bestiary/spell/item parsers
  adnd2eimport/           AD&D 2e spell/creature parsers
  encounters/             Encounter/combat behavior tests
  spellbooks/             Spellbook behavior tests
  participation/          Game membership, Character assignment/selection, death
  playerview/             Role-filtered views, Loot, role-checked transfers
  stores/                 Unified Store/Item behavior and record hooks
  characterdeletion/      Belongings preview and safe Character deletion
  transfers/              Atomic item and coin transfers
  recordupdate/           Guarded/optimistic record updates
  currency/               Denomination registry and validation
  integration/            Cross-package lifecycle and player-view tests
  ui/                     Embedded frontend build output
src/
  App.vue                 Placeholder
  lib/                    Reusable frontend domain helpers
  main.ts                 Vue bootstrap
data/                     User-supplied source JSON; Git-ignored
pb_data/                  Runtime data; disposable and Git-ignored
docs/                     Design and developer documentation
scripts/                  Development, release and start helpers
```

## Commands

```sh
bun ci
bun run build             # vue-tsc + vite build into server/ui/dist
bun run typecheck
bun run dev               # Vite only
bun run dev:all [DATA]    # Go backend + Vite; default pb_data
go -C server test ./...
go -C server run . serve --http=127.0.0.1:8090 --dir=../pb_data
go -C server run . --dir=<data> catalog-import <system-key> <json>
go -C server run . --dir=<data> dnd5e-import <spells|bestiary|items> <json>
go -C server run . --dir=<data> adnd2e-import <spells|bestiary> <path> [pages]
```

## Existing collections

Migrations live in `server/migrations/`; read the relevant migration for exact fields.

| Collection | Purpose |
|---|---|
| `systems` | Rulesets (`dnd5e`, `adnd2e`, `ose`). |
| `profiles` | Local display labels; not accounts. |
| `games` | Mechanics container: name, system, GM profile, encounter visibility. |
| `game_memberships` | A Player's membership in a Game, with optional `selected_character`. Unique per game/profile. |
| `characters` | Character name, game, owner profile, `dead` flag. |
| `catalog` | Imported items, spells, creatures; `original_json` preserves source data. |
| `stores` | Unified game-scoped Inventory/Stash/Loot: `kind`, optional `character`, location, Inventory-only capacity, currency balances, `visible`. |
| `inventory_items` | Items belonging to one Store via `store`, with quantity, weight, notes, containers, optional catalog reference. |
| `spellbooks` / `spellbook_spells` | Character spellbooks and catalog spell references. |
| `encounters` / `encounter_creatures` | Reusable preparation groups. |
| `combats` / `combatants` | Live combat state, initiative, HP, conditions, ordering, player display flags. |

There are no campaign, entity, relation, mention, map, FTS or random-table collections.

## Key backend behavior

- `server/main.go`: embeds `ui`, registers migrations and record hooks, adds CLI catalog importers, and calls `transport.RegisterRoutes` from its `OnServe` callback.
- `server/transport/routes.go`: binds HTTP requests and mounts the custom routes; domain packages expose operations, not route registration:
  - `participation`: `/join`, `/select`, `/assign`, `/mark-dead` under `/api/olise/participation/`
  - `playerview`: `/view`, `/choices`, `/transfers/item`, `/transfers/coins`, `/loot`, `/loot/reveal` under `/api/olise/playerview/`
  - `characterdeletion`: `/preview` and `/delete` under `/api/olise/character-deletion/`
  - `/api/olise/transfers/item`, `/api/olise/transfers/coins`, `/api/olise/records/{collection}/{id}/update`
- `participation`: joins a Profile to a Game, selects an owned Character, lets the GM assign/reassign and mark dead; validates membership and selection ownership.
- `playerview`: role-filtered Player/GM view of Characters, Stores and Spellbooks; accessible Stores and transfer pairs; role-checked item/Currency transfers; Loot creation and reveal. Reveal saves the Loot and broadcasts a dedicated game-scoped `loot.revealed` realtime event.
- `stores`: hooks automatically create one Inventory per Character in the same transaction, validate Store/Item ownership and containment, keep Loot hidden by default, protect Inventory deletion and Game/System changes, and forbid moving a Character to another Game.
- `characterdeletion`: previews belongings then atomically moves them to existing/new hidden Loot or explicitly discards them before deleting the Character; direct Character deletion requests are blocked.
- `transfers`: atomic item/coin moves between Stores; guards containers against cycles, same-Game constraints, split stacks and nested contents.
- `recordupdate.Update`: guarded field updates with conflict detection; `stores` balances are special and `inventory_items` compares its `store`.
- `currency`: server-side denomination registry; the frontend `src/lib/systems.ts` registry must agree.
- `server/migrations/20261031000000_initial_schema.go` is the single pre-release baseline. It creates all collections in final form (including `game_memberships` and unified `stores`) and seeds `dnd5e`, `adnd2e` and `ose`; add new migrations after it.

## Key frontend helpers

| File | Use |
|---|---|
| `src/lib/systems.ts` | Typed built-in system capability registry. |
| `src/lib/catalogFilters.ts` | Shared catalog filter definitions/matching. |
| `src/lib/catalog.ts` | Catalog types/helpers. |
| `src/lib/combatSetup.ts` | Pre-combat participant/HP resolution. |
| `src/lib/liveCombat.ts` | Live HP/initiative/damage validation. |
| `src/lib/playerEncounter.ts` | Player-view visibility/selection helpers. |
| `src/lib/encounterOrder.ts` | Initiative/manual ordering. |
| `src/lib/stores.ts` | Store kinds, visibility, player accessibility, transfer targets/choices, Inventory lookup. |
| `src/lib/inventory.ts` | Stored-item container/tree helpers (`storedItemRows`, `itemsInStore`) over unified Stores. |
| `src/lib/currency.ts` | Currency types/formatting. |
| `src/lib/dice.ts` | Dice evaluation. |
| `src/lib/cardPrint*.ts`, `printCards.ts` | A4/card layout and print helpers. |
| `src/lib/records.ts` | Guarded-update conflict fields. |

The frontend framework is Vue 3 + TypeScript + Vite + Tailwind CSS 4. The old views/components are gone; the helpers remain. No app store or UI exists yet. Do not add note/world screens.

## Conventions

- Versioned migrations; never mutate an applied migration.
- PocketBase collection rules are public for the trusted LAN.
- Keep stable catalog record IDs; imports preserve them.
- Use transactions for multi-record operations.
- Do not commit `data/`, `pb_data/`, generated frontend output, binaries or personal content.
- Do not restore the removed frontend or the removed world/notes layer.
- Do not remove live combat/Turn Tracker; it is core scope and the future Obsidian embed target.
- Obsidian stays external. If future links are added, keep encounter and Turn Tracker views URL-addressable and embeddable; do not reintroduce note storage.
- Use conventional commits and atomic changes.
- Use Context7 for current library docs when a task depends on a library API.

## Orientation reading order

For most tasks:

1. `server/main.go`, then `server/transport/routes.go` when tracing an HTTP request
2. the migration for the collection you are touching
3. the package/helper named in the task
4. `src/lib/systems.ts` when system-specific behavior matters
5. `README.md` for user-facing behavior

Do not re-read the whole repository unless the task is genuinely cross-cutting.
