# 09: Preserve belongings when deleting a Character

**What to build:** Let the GM delete a Character safely, warning about items and Currency in its Inventory and personal Stashes and offering to move all belongings to Loot or explicitly discard them.

**Blocked by:** 06 — Create personal and party Stashes; 07 — Prepare and reveal Loot.

**Status:** ready-for-agent

- [ ] Only the GM is offered Character deletion in the application flow. Identify and warn about items and Currency across the Character's Inventory and every personal Stash before deleting a Character with belongings.
- [ ] Offer to move all belongings to existing Loot in the same Game or newly created hidden Loot; preserve nested containers and Currency, including unsupported balances without silent loss.
- [ ] Alternatively allow explicit confirmation to discard belongings; delete the Character's Inventory and personal Stashes, leaving party Stashes unaffected.
- [ ] Preservation and deletion are atomic: a failed operation leaves the Character and belongings intact. If unsupported balances cannot be preserved safely, report failure instead of discarding them.
- [ ] Test empty and populated Characters, several Stashes, existing and new destinations, nested contents, Currency, explicit discard, failures, and unaffected party Stashes.

The parent specification is `../spec.md`. These are trusted-LAN application rules, not a claim of authentication or server-enforced authorization.
