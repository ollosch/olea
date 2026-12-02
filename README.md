# Olise

A local-network TTRPG companion for preparing games and managing the details at the table. The frontend is being redesigned; the current frontend is a placeholder.

## Current scope

Olise manages the catalog (items, spells and creatures), Game membership and selected Characters, their belongings through unified item and Currency Stores (Inventories, Stashes and Loot), spellbooks, encounters and live combat/Turn Tracker. Notes stay in Obsidian: there is no vault import, note storage, map layer or random-table feature. Future Obsidian integration is one-way, linking into Olise encounters and the Turn Tracker.

## Architecture

- Vue 3, Vue Router, TypeScript, Vite, Tailwind CSS and Reka UI for a responsive web interface.
- PocketBase embedded in a Go application for SQLite storage, the API and realtime subscriptions.
- The production frontend is embedded in the Go executable. Players connect through a browser on the same network; no internet access is required at runtime.

This is a trusted-LAN application. Profiles are lightweight local labels for Game membership, Character ownership and GM assignment, not login accounts. Game membership, selected-Character views, hidden Loot and role restrictions are application behaviour, not confidentiality: the app implements no authentication or game-level authorization, and other devices on the network can still query local records through the API.

## Players, characters and stores

Players join a Game through a membership. A Player is a local Profile, not a login account, and may own multiple Characters in a Game. Selection is optional and limited to the Player's own Characters in that Game; the GM assigns and reassigns Characters. A Character belongs to exactly one Game and uses that Game's System, and every Character automatically receives exactly one Inventory. The GM's `dead` flag records Character death without deleting the Character or moving its belongings.

All belongings live in one game-scoped `stores` collection:

- **Inventory**: exactly one per Character, created automatically, with optional carrying capacity. Creatures have no Inventory.
- **Stash**: personal to a Character or party-wide (no Character); a Game may have several of each, with optional location text.
- **Loot**: GM-prepared for any purpose, with an optional location reminder, hidden by default, and revealed to all Players in the Game.

A Player sees only the Selected character's Inventory, personal Stashes and Spellbooks, plus party Stashes and revealed Loot even when no Character is selected. The GM sees every Store, Character and Spellbook in the Game. Visibility is application behaviour, not a security boundary.

### Transfers

Items and Currency move between Stores in the same Game. A Player can move in either direction between the Selected character's Inventory and an accessible personal or party Stash or revealed Loot; Player transfers between two non-Inventory Stores are not offered. The GM can transfer between any two Stores in the Game. Transfers require positive quantities and same-Game destinations, validate container destinations and prevent container cycles, move nested contents with a container, split stacks without duplication or loss, and update both Stores atomically. Currency is tracked per Store: balances are nonnegative safe whole numbers, supported-denomination checks apply, unsupported denominations are retained, and guarded updates use conflict detection.

### Loot reveal and realtime

Revealing Loot saves its `stores` record with `kind` `loot` and `visible` true. PocketBase's normal record realtime broadcast is the event mechanism; no separate websocket protocol is used. Clients subscribe to `stores/*` (or `stores/<lootId>`) and receive an `update` action. A client shows the popup only when the update belongs to its current Game, has kind `loot`, has `visible` true, and the client previously saw that Loot as hidden, so a reconnect or initial snapshot does not pop up old Loot. The exact popup presentation, reconnect/deduplication behaviour, and the split-screen Inventory/Store equipment workflow are deferred to the future interface; the current frontend is a placeholder.

### Character death and deletion

The GM marks a Character dead through the participation route; this does not delete it, move belongings or reveal Loot, and the Character can still be selected. Characters must be deleted through the character-deletion routes, not directly. Preview reports the items, quantities and Currency in the Character's Inventory and personal Stashes. If belongings exist, deletion requires moving all of them to existing Loot or newly created hidden Loot in the same Game, or explicitly discarding them. Nested contents move together, the Character's Inventory and personal Stashes are removed, and party Stashes remain. A failed preservation or deletion leaves the Character and belongings intact.

### Routes and schema

The baseline migration defines the current schema directly, and the database contains only disposable test data. Update the baseline instead of adding compatibility migrations, backfills or data-preservation code for old test databases. All collections are publicly readable and writable through PocketBase's API, and the custom routes below are unauthenticated; on the trusted LAN they are interaction rules, not access controls. The routes are bound in `server/transport/routes.go`; `server/main.go` mounts them with `transport.RegisterRoutes`, while the domain packages expose operations rather than HTTP handlers.

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/olise/participation/join` | Join a Game with a Profile |
| POST | `/api/olise/participation/select` | Select or clear the Player's Character |
| POST | `/api/olise/participation/assign` | GM assigns a Character to a Player |
| POST | `/api/olise/participation/mark-dead` | GM marks a Character dead |
| POST | `/api/olise/playerview/view` | Role-filtered view of Characters, Stores and Spellbooks |
| POST | `/api/olise/playerview/choices` | Available transfer pairs for the role |
| POST | `/api/olise/playerview/transfers/item` | Role-checked item transfer |
| POST | `/api/olise/playerview/transfers/coins` | Role-checked Currency transfer |
| POST | `/api/olise/playerview/loot` | GM creates hidden Loot |
| POST | `/api/olise/playerview/loot/reveal` | GM reveals Loot and triggers a realtime update |
| POST | `/api/olise/character-deletion/preview` | Report a Character's belongings |
| POST | `/api/olise/character-deletion/delete` | Preserve or discard belongings, then delete |
| POST | `/api/olise/transfers/item` | Atomic item transfer |
| POST | `/api/olise/transfers/coins` | Atomic Currency transfer |
| POST | `/api/olise/records/{collection}/{id}/update` | Guarded compare-and-update |

## Develop

Requirements: Node.js 20.19+ or 22.12+ (a current LTS is recommended), bun, and Go 1.27 or newer. These are development tools, not prerequisites for running a built binary.

```sh
bun ci
bun run build
```

From the repository root, start the backend and frontend together:

```sh
bun run dev:all
```

Open **http://127.0.0.1:5173**. Press Ctrl+C to stop both services. The backend uses `pb_data/` by default; pass a directory to use a different database:

```sh
bun run dev:all -- /path/to/data
```

Set `OLEA_API_PORT` or `OLEA_FRONTEND_PORT` if the default ports (8090 and 5173) are occupied. The script builds the embedded frontend if it has not been built yet; frontend edits then update through Vite. Run `bun run typecheck` to check TypeScript.

To run the services separately, use `go -C server run . serve --http=127.0.0.1:8090 --dir=../pb_data` and `bun run dev` in separate terminals. To start only the backend with a chosen data directory, use `scripts/start-server.sh /path/to/data`.

## Tests

Run the backend tests with `go -C server test ./...`. They cover fresh-schema and backup/restore checks plus participation, player views, Stores, transfers and character deletion against temporary databases. The reusable TypeScript domain helpers have checks in `src/lib/*.test.ts`, which can be run with Bun. The previous browser suite was removed with the frontend; new interface tests, including the split-screen transfer workflow and Loot popup, will follow the new design.

## Build and run

### Ready-to-run release packages

The release script builds the Vue frontend, embeds it in Olise, and creates ZIP packages containing a self-contained executable and a short start guide. It targets Linux, Windows and macOS on both amd64 and arm64:

```sh
./scripts/package-release.sh 1.0.0
```

The archives are written to `dist/release/` (or pass an output directory as the second argument). Building requires bun, Go and `zip`; the downloaded package does not require Node.js, Go, Docker or internet access to run. Cross-built packages still need a native smoke test on each target OS before a release is considered platform-verified.

Extract the matching archive and start the executable from a terminal: `./olise` on Linux/macOS, or `olise.exe` in PowerShell on Windows. Keep that terminal open. Olise prints the local browser URL and detected network addresses when it is ready. Open a printed address on another phone or computer connected to the same Wi-Fi/local network. On first run, permit Olise through the host firewall for **private/local networks only**; if a device still cannot connect, check that both devices are on the same network and that the firewall allows the selected port. Avoid exposing Olise to the public internet: this is a trusted-LAN application without authentication or game-level access controls.

By default, game data is stored separately from the executable in the OS user configuration folder: `%AppData%\Olise` on Windows, `~/Library/Application Support/Olise` on macOS, and `$XDG_CONFIG_HOME/Olise` (normally `~/.config/Olise`) on Linux. Keep this entire `Olise` folder when upgrading or replacing the executable. For a custom writable location, pass PocketBase's `--dir` flag, for example `./olise serve --http=0.0.0.0:8090 --dir=/path/to/olise-data` (PowerShell: `./olise.exe serve --http=0.0.0.0:8090 --dir='D:\OliseData'`). The host address/port can also be changed with `--http=ADDRESS:PORT`; use `0.0.0.0` to accept connections on LAN interfaces.

### Build from source

```sh
bun ci
bun run build
go -C server build -o ../bin/olise .
./bin/olise serve --http=0.0.0.0:8090 --dir="$HOME/.config/Olise"
```

On Windows, build to `../bin/olise.exe` and run `bin\olise.exe` with the same arguments. PocketBase's admin UI is at `/_/`.

The binary also defaults to `serve --http=0.0.0.0:8090` if started with no arguments. Its default data directory is the OS user configuration folder described above; an explicit `--dir` overrides it. The data directory contains the SQLite database and other runtime files; it is local game data and must not be committed.

On upgrade, stop the running server, replace it with the newly built version, and start it again with the same `--dir`. Version-controlled Go migrations in `server/migrations/` are applied automatically on startup and record their applied versions in the database. Keep the data directory when upgrading. Back it up only while the server is stopped; do not copy only the live SQLite database. To initialize a fresh install, start the server with an empty data directory and PocketBase will create the schema and seed the `dnd5e`, `adnd2e` and `ose` system identifiers.

## Backup and restore

Back up the **entire PocketBase data directory**, not just its SQLite database. It contains game records, imported catalog content, alternate descriptions and notes, uploaded files, and PocketBase metadata. Stop Olise first (Ctrl+C in the terminal running it), then copy the directory to a separate location outside the data directory. Keep backups somewhere safe and separate from the application install; the directory can contain private game data.

On Linux, for the default data directory:

```sh
mkdir -p "$HOME/olise-backups"
cp -a "$HOME/.config/Olise" "$HOME/olise-backups/Olise-2026-11-01"
```

On macOS, the default data directory is `~/Library/Application Support/Olise`; copy that complete folder while Olise is stopped. Create the parent backup folder first if it does not exist. On Windows, stop Olise and use File Explorer to copy the complete `%AppData%\Olise` folder to a separate backup location. Do not copy only `data.db`.

To verify or restore a backup, copy the **whole backed-up directory** to a new location whose destination path does not already exist, then start Olise with that location as `--dir`. This leaves the original data untouched and lets PocketBase apply any pending migrations during startup:

```sh
cp -a "$HOME/olise-backups/Olise-2026-11-01" ./Olise-restore-check
./bin/olise serve --http=127.0.0.1:8090 --dir=./Olise-restore-check
```

On Windows, copy the backed-up folder to a new folder such as `Olise-restore-check` in File Explorer, then pass that folder to `bin\olise.exe serve --http=127.0.0.1:8090 --dir=./Olise-restore-check`. Check that expected games and catalog records are present before relying on the restored copy. To replace the original data after verification, stop Olise, move the current data directory aside, and copy the verified restored directory into its place; never merge a restore into a running or non-empty data directory. Keep the backup until the restored instance has been checked.

## Local catalog imports

Catalog imports are explicitly invoked on the host; the application does not fetch or bundle reference data. `go -C server run . --dir=/path/to/olise-data catalog-import <system-key> <json-file>` accepts the source-neutral JSON interchange format below. Omit `--dir` to use the OS user configuration folder described above. The importer updates records with the same system/type/source/source_id and leaves alternate descriptions and notes intact.

```json
{
  "records": [
    {
      "type": "spell",
      "source": "SYNTHETIC",
      "source_id": "sample-spark",
      "name": "Sample Spark",
      "level": "0",
      "school": "V",
      "original": { "entries": ["A brief invented description."] }
    }
  ]
}
```

Supported record types are `item`, `spell`, and `creature`. Each record requires a source, stable source ID, name, and original JSON; creature type and challenge rating fields are available for later importers. The command prints created/updated totals and fails on invalid or duplicate identities. Use invented fixtures for development; do not commit personal reference files.

For the supplied 5etools-style D&D 5e sources, use
`go -C server run . --dir=pb_data dnd5e-import bestiary ../data/dnd5e_bestiary-mm.json`
`go -C server run . --dir=pb_data dnd5e-import spells ../data/dnd5e_spells_phb.json`
`go -C server run . --dir=/path/to/olise-data dnd5e-import items ../data/dnd5e_items.json`.
Paths are relative to `server/` because of `go -C server`. These importers retain complete source objects, including fields not yet modeled, and report skipped records or warnings. Spell schools are normalized to names; monster imports support string/object creature type and CR, fractional CR, HP average/formula, Dexterity and actions. Item imports retain type, weight, value, rarity and resolve available `_copy` inheritance with append/insert/replace entry modifications while preserving the original `_copy` definition in source JSON. Unresolved bases and unsupported modifications are skipped with warnings. `itemGroup` bundle definitions are counted and deliberately not imported as standalone items. Missing stats are preserved in original JSON and are not invented. Source JSON remains local and is not included in the repository.

AD&D 2e is available as a system after migration. Import the supplied local spell index and pages together using `go -C server run . --dev=false --dir=/path/to/olise-data adnd2e-import spells ../data/adnd_spell_list.json ../data/adnd_spell_pages.json`; import the saved creature site with `go -C server run . --dev=false --dir=/path/to/olise-data adnd2e-import bestiary ../data/adnd_monstrous_compendium`. Import counts and warnings include duplicate or missing spell pages, unrecognized infoboxes, missing creature pages and multi-column/absent stat tables. Spell page IDs and creature appendix paths are stable import identities; reimport preserves alternate descriptions and notes. Full spell wikitext and the original creature content HTML are retained locally and rendered as text and tables rather than executed. The source-book filter uses the first recognizable cited book. Complex wiki syntax and creature variants may require consulting original source data; source files can be incomplete. For simple single-column whole-number hit dice with an optional positive bonus, encounter HP can be rolled using d8s; ambiguous, fractional or variable hit dice remain manual. No reference material is bundled.

For D&D 5e carrying weight, coins use the standard 50 coins per pound; each denomination is stored and displayed as a separate nonnegative whole-number balance. This is a fixed 5e convention in Olise, not a configurable variant rule.

Currency balances are stored as a denomination-keyed JSON object in `balances` on each Store. Unsupported balances are retained and cannot be silently removed or changed. Guarded balance edits and transfers check the game's registered denomination set; the server's `server/currency` registry must be updated alongside the frontend capability definition for each built-in system.

AD&D 2e and unknown systems currently have no verified denomination or coin-weight rules configured. Unsupported nonzero balances remain visible, and their coin weight and carried total are unknown. Item weights and capacity can still be entered in manual units.

## Encounters and player display

Encounters are reusable preparation groups; starting combat creates independent live participants whose HP, initiative, conditions and notes are separate from preparation. The GM can optionally expose the active encounter, initiative, enemy names, enemy HP and conditions for player display. These settings are all off by default and only hide details in the UI. This is a trusted-LAN application: they are not access controls, and connected devices can still query local records through the API.

D&D 5e uses highest initiative first and supports d20 initiative and Dexterity-derived modifiers. AD&D 2e and unregistered systems use manual turn order and initiative; arrows arrange participants. The active participant remains selected when ordering changes. AD&D creature HP rolls are available only for the simple hit-dice notation described above.

## Paper cards

The reusable card-layout and presentation helpers remain in `src/lib/`, including A4 dimensions, duplex pairing and system-specific card content. Print screens and browser-print tests will need to be rebuilt with the new interface. Physical printer scaling and registration still need hands-on verification.

## Local data

`data/` contains user-provided reference material for catalog imports and is deliberately Git-ignored. Keep it until the final catalog import is verified. Runtime PocketBase data, dependencies, generated frontend assets and binaries are ignored too. Never commit personal source material or game databases.

## Built-in system capabilities

`src/lib/systems.ts` defines the typed built-in capability registry. A game resolves its stable system key through its expanded `system` relation; missing, mismatched and unregistered references use the neutral manual fallback. The contracts describe encounter ordering and optional initiative rolls, creature HP interpretation, catalog filters, and denominations and weight. Generic dice evaluation remains in `src/lib/dice.ts`.

To add a built-in system:

1. Implement `SystemCapabilities` in a built-in frontend module and register it in `src/lib/systems.ts` with a stable key. Define ordering, optional initiative and HP rules, catalog filters and presentation, currency, weight units and catalog item-weight interpretation. Supply `cards` presentation functions for system-specific spell fields, creature stats/actions/flavour and item fields, or use `neutralCardPresentation` for unsupported formats. Shared card builders handle layout, notes and warnings without parsing system source formats. Use manual or unknown fallbacks for unverified rules.
2. Register the same stable key and denomination keys in `server/currency/currency.go`; seed the system record with a versioned migration, and add an importer if local source data is available. The frontend registry controls presentation; the server registry enforces currency edits and transfers.
3. Add invented fixtures and tests covering the capability module, persistence, conflicts and transfers. `src/lib/inventedSystem.test.ts` and the invented server currency tests demonstrate different rules without runtime plugins or reference content.

Shared collections own game data, transactions and user edits. Catalog originals remain in `original_json`, and reimports preserve alternate descriptions and notes. Currency balances retain unsupported keys; combat records store the active participant independently of display order. The registry does not load runtime plugins or reference content.

Catalog filters use the same definitions and matching helpers in browsing and pickers. Common imported attributes remain queryable columns; additional system-specific attributes can be read from paths under the preserved `original_json` object without adding shared schema columns. The new interface will load the selected system and type for filtering and pagination; very large catalogs may need a server-side query strategy later.

Frontend helper checks can be run with `bun src/lib/inventedSystem.test.ts` and the other `src/lib/*.test.ts` files. The Go suite includes fresh-schema, backup/restore and domain behavior coverage.
