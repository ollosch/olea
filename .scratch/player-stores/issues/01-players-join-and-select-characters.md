# 01: Players join Games and select Characters

**What to build:** Players join a Game independently of Characters and may select or switch among their own Characters in that Game. The GM assigns or reassigns Character ownership; Characters can remain unassigned and Players can remain without a selection.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] A Player can join a Game with no selected Character, own multiple Characters there, and select or switch among eligible Characters.
- [ ] Selection rejects another Player's Character and Characters from another Game; a Character belongs to one Game and uses its System. Invalidate an existing selection if ownership changes or the Character is deleted.
- [ ] The GM can assign, reassign, or leave Characters unassigned; model these as trusted-LAN application interactions, not authentication or access control.
- [ ] The selection state is usable by the later Player-view and transfer flows. A dead Character remains selectable when death is introduced.
- [ ] Exercise membership, selection, switching, assignment, and invalid cases at the application and persistence boundaries; update relevant documentation.

The parent specification is `../spec.md`. The frontend is a placeholder; detailed UI design is deferred.
