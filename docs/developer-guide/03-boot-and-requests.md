# 03 — Boot, HTTP and realtime

## Learning goals

Trace server startup, a normal PocketBase collection call, a custom transaction, and realtime updates. Understand which constraints come from schema, request hooks, frontend logic or Go domain functions.

## The short version

`server/main.go` creates an embedded PocketBase app, registers domain record hooks, a balance-protection request hook, migration support, CLI commands and `transport.RegisterRoutes`, configures embedded frontend serving and starts the app. A browser can call normal `/api/collections/...` endpoints through the PocketBase SDK; `server/transport/routes.go` binds custom `/api/olise/...` JSON requests and calls Go domain packages. The current deployment is trusted-LAN and does not authenticate callers, though the participation/playerview/deletion routes do check the supplied Profile and role.

## Startup

1. `main` finds `os.UserConfigDir()` and uses its `Olise` child as the default data directory. With no arguments, it appends `serve --http=0.0.0.0:8090`; explicit flags/commands are handled by PocketBase/Cobra.
2. `pocketbase.NewWithConfig` constructs the app. `_ "olise/migrations"` causes migration registration during package initialization. `migratecmd.MustRegister` adds migration commands.
3. Domain hooks and Cobra commands are registered before `app.Start()`: `participation` validates membership/selection, `stores` creates Inventories and validates Stores/Items, and `characterdeletion` blocks direct Character deletion. Imports explicitly call `RunAppMigrations()` before operating; normal serving applies registered migrations at startup as described in the project README.
4. The `OnServe` callback calls `transport.RegisterRoutes(e)`, which mounts every `/api/olise/*` route from `server/transport/routes.go`; domain packages expose operations but do not register HTTP routes.
5. `//go:embed all:ui` embeds the `server/ui` tree at compile time. `vite.config.ts` builds the frontend into `server/ui/dist`. The same `OnServe` callback requires `ui/dist/index.html`, serves embedded files, and routes `/` to `/games`; SPA fallback is enabled by `apis.Static(public, true)`.
6. A separate `OnServe` hook binds the listener, prints the data directory and detected addresses, and calls `e.Next()`. Explicit HTTP address/port can override the default.

The source contains a placeholder to make a Go build possible before building the frontend, but the server reports an error on serve if `ui/dist/index.html` is missing. Build assets **before** building the production Go executable; embedding is compile-time. In development Vite proxies `/api` and `/_/` to the server (`vite.config.ts`).

## Ordinary collection request

Example: the game list in the new UI will call:

```ts
pb.collection('games').getFullList({ sort: 'name', expand: 'system' })
```

`src/lib/pocketbase.ts` constructs the SDK client. PocketBase handles its collection endpoint, rule evaluation, filtering/expansion, schema validation and persistence. The `games` schema comes from migrations; many collections call `setPublicRules`, which sets empty public rules. The client receives records and expanded relations. These records are not Laravel models with project-owned controllers or resource classes.

There is a request hook specifically for `stores`: `protectBalances` checks the request body and rejects direct create/update of `balances`. It calls `e.Next()` to continue the framework hook chain. Other `stores`/`inventory_items` hooks enforce kind, ownership, containment, automatic Inventory creation and Loot visibility defaults. Internal Go saves performed through domain functions are a different path from those client record requests; the guarded and transfer endpoints enforce their own rules.

## Custom request: guarded update

`src/lib/records.ts` supplies `guardedUpdate(collection, snapshot, fields)`:

1. It checks frontend field allowlists and constructs `expected` from the saved snapshot. For inventory items it also includes `store`, to detect movement.
2. It sends `POST /api/olise/records/{collection}/{id}/update` with `{ expected, fields }`.
3. The handler in `server/transport/routes.go` binds JSON and calls `recordupdate.Update(re.App, ...)`. It returns 409 for `ErrConflict`, 400 for other errors, and 204 for success.
4. `server/recordupdate/update.go` independently validates collection/field allowlists and required expected fields. Inside a transaction it loads the record, compares all supplied expected fields, checks currency constraints if relevant, then saves.
5. The caller handles a conflict by refreshing authoritative values and notifying the user. The UI must decide how drafts survive a refresh.

This is compare-and-update, not a universal version check. `VersionedRecord` includes `updated`, but this implementation compares an explicit set of fields; `updated` is not used as a revision token. The frontend helper sends all configured conflict fields, while the backend checks the expected keys it is given and requires an expected value for each field being written. Protecting a new field requires coordinating **both** allowlists and deciding what must be compared.

## Custom request: transfer

The equipment UI posts an item ID, quantity and destination Store to `/api/olise/transfers/item`. The handler in `server/transport/routes.go` binds `transfers.ItemRequest`, calls `transfers.Item`, returns 204 on success and a bad-request response on error. In one transaction `Item` loads the item and both Stores, verifies same-Game ownership and quantity/containment constraints, then moves or splits the item. For a container, `moveContents` recursively updates descendants. Currency uses a separate atomic transfer endpoint. The `playerview` transfer routes wrap the same functions with role and Store-access checks. See the complete flow in [05](05-journeys-and-recipes.md).

`server/transport/routes.go` binds JSON for the participation, playerview and character-deletion routes and calls the domain packages; those operations verify the supplied Profile, role and Game relationships as application rules. The plain `/api/olise/transfers/*` and record-update routes are domain consistency checks, not caller authorization. If online access is added, a custom route must check the authenticated caller and every affected source/destination even if collection API rules are also tightened.

## Realtime and reconnection

The new UI will subscribe to relevant collections using `pb.collection(...).subscribe('*', callback)`. The callbacks reload affected data; they are not client-side transactions and can receive multiple events. It should unsubscribe on unmount and re-subscribe on reconnect/focus. Health checks and reconnect behavior are UI work still to be built.

Revealing Loot saves the `stores` record with `visible` true and, after the transaction commits, broadcasts a dedicated game-scoped event. Clients subscribe to `playerview.LootRevealTopic(gameID)` (`olise:game:<gameID>:loot-reveal`) and receive an event whose type is `loot.revealed` and whose payload contains the game and the Loot view. The generic `stores` update is only for refreshing views; it is not the popup trigger, so unrelated Store edits do not cause false popups. Repeating reveal for already-visible Loot does not broadcast again. `server/playerview` documents this as a display rule, not confidentiality.

This is not a full offline-first app: there are no queued writes or local database sync. A disconnected browser can display old information until it refreshes; a failed write should not be assumed committed. The future UI must decide how active drafts survive realtime refreshes.

## Status and errors

The custom endpoints use JSON or 204 on success. Examples: update and transfers return 204, invalid input returns 400, and a stale guarded update returns 409. This is the current Olise implementation, not a promise that every PocketBase endpoint uses identical statuses. Errors can be translated by the frontend (`isConflict`, `transferError`). Never rely solely on a screen message as proof of which server check ran.

## Checkpoint

You hide the “Transfer coins” button for a player. Can that player still invoke the endpoint directly?

**Suggested answer:** On the current trusted-LAN system, yes for the plain `/api/olise/transfers/coins` route: it checks the Stores, Game and balances but not membership or role. The `/api/olise/playerview/transfers/coins` route does check the supplied Profile/role and Store access, so hiding a button is still not a security boundary against direct API calls.

Next: [04 — Imports and migrations](04-imports-and-migrations.md).
