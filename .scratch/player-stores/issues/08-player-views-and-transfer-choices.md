# 08: Apply Player views and transfer choices

**What to build:** Present personal and shared belongings according to the selected Character and offer Players transfers between that Character's Inventory and an accessible Stash or visible Loot.

**Blocked by:** 01 — Players join Games and select Characters; 06 — Create personal and party Stashes; 07 — Prepare and reveal Loot.

**Status:** ready-for-agent

- [ ] A Player sees only the selected Character's Inventory, personal Stashes, and Spellbooks; switching Characters switches the personal view. Without a selection, no personal belongings are shown.
- [ ] All Players in a Game see party Stashes and revealed Loot even without a selected Character; the GM sees all Game Stores and personal Character information.
- [ ] A Player with a selected Character can move items and Currency in either direction between its Inventory and an accessible personal or party Stash or visible Loot; items deposited in Loot remain available.
- [ ] Player-facing flows do not offer direct transfers between non-Inventory Stores or transfers involving another Character's personal Store or hidden Loot. The GM can transfer between any Stores in the same Game.
- [ ] Test these outcomes at the highest practical application boundary, including switching, no selection, multiple Players and Games, and hidden Loot. These are trusted-LAN interaction and display rules, not security guarantees.

The parent specification is `../spec.md`. Preserve the future UI requirement: Inventory on the left and another Store on the right. Detailed visual design and browser testing are deferred.
