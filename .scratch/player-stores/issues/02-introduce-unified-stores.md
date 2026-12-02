# 02: Introduce unified Stores

**What to build:** Introduce a game-scoped Store model that can represent an Inventory, Stash, or Loot, alongside the current storage model, so existing behavior remains usable while callers transition.

**Blocked by:** None (can start immediately).

**Status:** done

- [x] A Store can represent an Inventory associated with a Character, a personal or party Stash, and GM-prepared Loot; it can hold items and store-level Currency balances.
- [x] Store and Character relationships cannot cross Games; nested container items remain distinct from Stores.
- [ ] The existing Inventory and Stash operations and tests continue working during expansion; no data backfill or compatibility migration for disposable test databases is required.
- [x] Exercise the new Store model and its Game relationships at the persistence boundary using temporary data.

The parent specification is `../spec.md`. This is the expand step of a wide refactor; the old model is removed in ticket 05.

## Completion note

The full spec was delivered directly in its final unified form, so an intermediate compatibility stage was not verified. The final schema has no backfill or compatibility migration.
