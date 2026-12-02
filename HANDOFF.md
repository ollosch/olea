# Handoff: Olise schema simplification

## Repository state

- Repo: `/home/ollo/Code/olise`
- Branch: `refactor/simplify-schema`
- Last commit: `9c6e46b refactor: simplify profile and stash schema`
- This `HANDOFF.md` is an untracked working file.
- Database contains test data only. Nothing needs preserving. Edit the baseline migration directly; do **not** add compatibility migrations, backfills, or data-preservation code unless explicitly asked.
- The current frontend is a placeholder (`src/App.vue`). The previous full frontend exists only in git history. Do not assume views/components from the old UI are present.
- `server/ui/dist/` is generated and Git-ignored; rebuild with `bun run build` after frontend changes.

## Architecture reminder

One Go process embeds PocketBase:

- `server/main.go` starts PocketBase, registers migrations, custom routes and hooks.
- `server/migrations/20261031000000_initial_schema.go` is the single baseline schema.
- PocketBase collections are tables; relation fields are foreign keys (`MaxSelect: 1` = single value).
- API rules: `""` = public, unset/`null` = superuser-only, non-empty = filter expression. The app is trusted-LAN and currently public.
- Custom integrity routes live under `/api/olise/...`; ordinary CRUD uses PocketBase collection endpoints.
- `server/transfers/` handles atomic item/currency moves. `server/recordupdate/` handles guarded compare-and-update writes.

## Completed in this branch

- Removed `profiles.accent`.
- Removed the unused `inventories.stash` relation and `idx_inventories_stash`.
- Renamed `stashes.owner` to `stashes.character` (target is still the `characters` collection).
- Updated `server/transfers/transfers_test.go` fixture accordingly.
- Extended `server/migrations/schema_scope_test.go` to assert the removed/renamed fields.
- Updated `docs/REFERENCE.md` and `docs/developer-guide/02-domain-and-storage.md`.
- Verified: `go -C server test ./...` and `bun run typecheck` pass.

## Recommended next task: unify stores

Current model has two store tables plus an item table with two nullable foreign keys:

- `inventories`: character-carried store, capacity, balances.
- `stashes`: party/personal/location store, optional owning character, balances.
- `inventory_items.inventory` and `inventory_items.stash` point at either.
- `inventory_items.container` is item nesting (bag inside backpack), not a storage container.

Replace `inventories` + `stashes` with one game-scoped store table, for example `stores`:

- `game` (required relation to `games`)
- `kind` select: `carried`, `personal`, `location`, `party`
- `character` (optional relation to `characters`; required for `carried`, optional for `personal`)
- `name`, `location`, `notes`
- `capacity`, `capacity_known` (only meaningful for carried stores)
- `balances` (same currency JSON rules)
- optional `visible` flag if product requirements need it

Suggested constraints:

- Unique partial index: one `carried` store per character.
- Unique partial index: one `party` store per game.
- `carried` requires `character != ""`.
- `personal` optionally has a character; `location`/`party` normally do not.
- Keep nested item containment on `inventory_items` (rename to `parent_item` or keep `container`) separate from the store relation.

Then update:

- `inventory_items` to point at one store (`store` relation) instead of `inventory` + `stash`.
- `server/transfers/transfers.go`: `Endpoint{Inventory, Stash}` becomes a single store endpoint; keep same-game, positive quantity, container-cycle, split-stack and transaction checks.
- `server/main.go`: update `protectBalances` hook collection names and transfer routes if names change.
- `server/recordupdate/update.go` and `src/lib/records.ts`: update collection/field allowlists, expected-field construction and conflict fields.
- `server/currency/currency.go`: `Supported` currently reads `games`; keep game/system lookup correct.
- `src/lib/inventory.ts`, `src/lib/currency.ts`, `src/lib/systems.ts` and any helpers that mention inventories/stashes.
- Baseline migration and all related Go tests; add schema assertions for the new model.
- Docs: `README.md`, `docs/REFERENCE.md`, `docs/developer-guide/*`.

Important design notes:

- `visible` is a UI filter, not security. The collection API is public unless API rules are changed. Do not claim hidden loot is protected without authorization rules.
- Do not add authentication/authorization as part of this change unless explicitly requested.
- The item-level container and the storage container are different concepts; avoid ambiguous names.
- Since test data is disposable, renaming collections and dropping old ones directly in the baseline is acceptable.
- Preserve the currency guard invariants: nonnegative safe integers, no silent drop of unknown denominations, supported-denomination checks, atomic transfers, guarded compare-and-update.

## Verification

From repo root:

```sh
gofmt -w server/main.go server/migrations/*.go server/transfers/*.go server/recordupdate/*.go
go -C server test ./...
bun run typecheck
bun run build
```

Start a fresh server against a disposable directory, not `pb_data/`:

```sh
scripts/start-server.sh /tmp/olise-handoff-data
```

Check `/games`, `/api/health`, and the affected collection endpoints.

## Suggested prompt for the next session

> Read `HANDOFF.md`. On branch `refactor/simplify-schema`, implement the unified store model. The database is disposable, so edit the baseline migration directly and do not add compatibility migrations. Update the Go transfer/guarded-update code, frontend helpers, tests and docs, run the verification commands, and commit the change atomically. Do not add authentication unless I ask separately.
