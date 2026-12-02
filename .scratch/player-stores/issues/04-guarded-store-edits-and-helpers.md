# 04: Guarded Store edits and helpers

**What to build:** Allow clients to use unified Stores with the existing guarded-edit and shared domain behavior while preserving existing callers until the transition is complete.

**Blocked by:** 02 — Introduce unified Stores.

**Status:** ready-for-agent

- [ ] Currency balance edits on unified Stores retain compare-and-update conflict handling and supported-denomination checks.
- [ ] Reject invalid or stale edits and do not silently remove or alter unsupported denominations; preserve safe nonnegative whole-number balances.
- [ ] Shared inventory and Currency helpers work with unified Store records while existing callers remain functional.
- [ ] Integration and helper checks exercise observable successful, stale, and invalid edits.

The parent specification is `../spec.md`. This is a migration stage of the wide refactor; remove temporary compatibility only in ticket 05.
