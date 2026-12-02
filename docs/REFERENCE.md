# Olise reference

> Read this before exploring the repository. It exists so subagents do not re-analyse the whole app for every task. Verify specific files when a task depends on them, but start here.

## Current state

- Olise is a mechanics companion: catalog (items, spells, creatures), inventories, spellbooks, encounters and live combat/Turn Tracker.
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
  main.go                 PocketBase bootstrap, CLI commands, custom routes
  migrations/             Versioned PocketBase and raw SQL migrations
  catalogimport/          Source-neutral catalog import
  dnd5eimport/            5e bestiary/spell/item parsers
  adnd2eimport/           AD&D 2e spell/creature parsers
  encounters/             Encounter/combat behavior tests
  spellbooks/             Spellbook behavior tests
  transfers/              Atomic item and coin transfers
  recordupdate/           Guarded/optimistic record updates
  currency/               Denomination registry and validation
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
| `characters` | Character name, game, owner profile. |
| `catalog` | Imported items, spells, creatures; `original_json` preserves source data. |
| `inventories` | Character-carried inventory, capacity, currency balances. |
| `inventory_items` | Items with quantity, weight, notes, containers, optional catalog reference. |
| `stashes` | Party/personal/location stores with optional owning character and currency balances. |
| `spellbooks` / `spellbook_spells` | Character spellbooks and catalog spell references. |
| `encounters` / `encounter_creatures` | Reusable preparation groups. |
| `combats` / `combatants` | Live combat state, initiative, HP, conditions, ordering, player display flags. |

There are no campaign, entity, relation, mention, map, FTS or random-table collections.

## Key backend behavior

- `server/main.go`: embeds `ui`, registers migrations, adds CLI catalog importers, custom routes:
  - `/api/olise/transfers/item`
  - `/api/olise/transfers/coins`
  - `/api/olise/records/{collection}/{id}/update`
- `catalogimport.Import`: upserts by `system/type/source/source_id`, preserves record IDs, alternate descriptions and notes on reimport.
- `catalogimport.Parse`: validates the source-neutral interchange document; `dnd5eimport` and `adnd2eimport` produce it.
- `transfers`: atomic item/coin moves; guards containers against cycles and cross-game transfers.
- `recordupdate.Update`: guarded field updates with conflict detection; currency balances are special.
- `currency`: server-side denomination registry; the frontend `src/lib/systems.ts` registry must agree.
- `server/migrations/20261031000000_initial_schema.go` is the single pre-release baseline. It creates all collections in final form and seeds `dnd5e`, `adnd2e` and `ose`; add new migrations after it.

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
| `src/lib/inventory.ts` | Inventory/container helpers. |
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

1. `server/main.go`
2. the migration for the collection you are touching
3. the package/helper named in the task
4. `src/lib/systems.ts` when system-specific behavior matters
5. `README.md` for user-facing behavior

Do not re-read the whole repository unless the task is genuinely cross-cutting.
