# 07: Prepare and reveal Loot

**What to build:** Let the GM prepare Loot for any purpose, keep it hidden by default, and reveal it to all Players in the Game with a realtime signal for connected clients.

**Blocked by:** 01 — Players join Games and select Characters; 05 — Complete the Store transition and automatic Inventories.

**Status:** ready-for-agent

- [ ] Loot is game-scoped, can hold items and Currency, may have a free-text location as a GM reminder, and starts hidden from Players.
- [ ] Revealing Loot makes it visible to all Players in that Game, including Players without a selected Character; the GM can see hidden Loot.
- [ ] Connected clients in the relevant Game receive a realtime reveal event suitable for triggering the later automatic popup; do not claim client filtering is authorization.
- [ ] Verify preparation, default visibility, reveal, Game isolation of the Player-view behavior, and realtime event delivery at observable boundaries.

The parent specification is `../spec.md`. The frontend is a placeholder: popup design and browser verification are deferred to the future UI, but the automatic popup remains a requirement.
