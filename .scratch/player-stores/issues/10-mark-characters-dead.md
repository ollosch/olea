# 10: Mark Characters dead

**What to build:** Let the GM record that a Character has died without automatically deleting it or changing its belongings.

**Blocked by:** 01 — Players join Games and select Characters.

**Status:** ready-for-agent

- [ ] A Character can be marked dead while its record, Inventory, Stashes, and Spellbooks remain intact.
- [ ] Its owner can still select and inspect the dead Character; marking it dead does not move belongings, create Loot, or reveal Loot.
- [ ] Verify the death flag and selection behavior through the application and persistence boundaries.

The parent specification is `../spec.md`. Decisions about its belongings remain manual; deletion is covered by ticket 09.
