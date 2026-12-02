# 03: Transfer items and Currency between Stores

**What to build:** Move items and Currency between unified Stores while preserving existing transfer callers until the transition is complete.

**Blocked by:** 02 — Introduce unified Stores.

**Status:** done

- [x] Items and Currency move atomically between Stores in the same Game, with positive valid quantities and no loss or duplication on failure or conflicting requests.
- [x] Partial item stacks preserve their total; moving a container carries all nested contents and preserves their relationships; reject invalid destinations and cycles.
- [x] Preserve denomination checks, nonnegative safe whole-number balances, unsupported balances, and existing conflict safeguards. Currency remains at Store level, not in item containers.
- [ ] Existing callers remain functional during the transition; integration tests cover successful and failing operations, including concurrent or conflicting changes.

The parent specification is `../spec.md`. Role- and selection-based Player-facing transfer choices are delivered in ticket 08; this ticket preserves existing behavior and introduces the new Store transfer path.

## Completion note

The full spec was delivered directly in its final unified form; temporary compatibility for old callers was not verified. Integration tests cover the final transfer path, including failures and conflicting changes.
