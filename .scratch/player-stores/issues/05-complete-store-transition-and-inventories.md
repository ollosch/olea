# 05: Complete the Store transition and automatic Inventories

**What to build:** Complete the move to unified Stores so every Character automatically has exactly one Inventory, and retire the old storage model and its obsolete code.

**Blocked by:** 03 — Transfer items and Currency between Stores; 04 — Guarded Store edits and helpers.

**Status:** ready-for-agent

- [ ] Every Character automatically receives exactly one Inventory belonging to that Character and Game; duplicate or orphan Inventories are prevented. Creatures do not receive Inventories.
- [ ] Inventory carrying capacity may be unknown and is tracked only for Inventories. Each stored item belongs to one Store; container nesting stays separate.
- [ ] Existing supported item and Currency workflows, hooks, guarded edits, and transfers operate using unified Stores, with tests passing.
- [ ] Remove superseded Inventory/Stash structures, temporary compatibility paths, unused code, and obsolete references after all callers have moved; update affected documentation.
- [ ] Modify the disposable baseline directly; do not introduce migrations, backfills, or preservation code for old test databases. Verify against a fresh database.

The parent specification is `../spec.md`. This is the contract step of the wide refactor. Do not remove unrelated user work.
