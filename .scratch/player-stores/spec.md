# Player participation and Stores

Status: ready-for-agent

## Problem Statement

Players need to keep track of what their Characters carry, what is stored elsewhere, and what the Game master has prepared for them to find. The current model separates Inventories and Stashes into different structures, does not explicitly model Players joining Games or choosing a Character, and cannot represent GM-prepared Loot and its reveal in the agreed way. This makes ownership, visibility, transfers, and Character deletion difficult to express consistently.

## Solution

Let Players join a Game and optionally select one of their own Characters in that Game. Represent the three kinds of Store—Inventory, Stash, and Loot—using one shared game-scoped model, while preserving their different purposes and player-facing visibility. Give each Character exactly one automatically created Inventory, allow multiple personal and party Stashes, and let the GM prepare hidden Loot and reveal it to all Players.

Players move items and Currency between their selected Character's Inventory and an accessible Stash or visible Loot; the GM can move belongings between any Stores in the Game. Character deletion warns about belongings and offers to move them to Loot. The GM can mark a Character dead without deleting it or changing its belongings.

## User Stories

1. As a Player, I want to join a Game without a Character, so that I can participate before one is assigned.
2. As a Player, I want my local Profile to represent me, so that I can participate without a login account.
3. As a GM, I want to assign a Character to a Player, so that the Player can use it in the Game.
4. As a GM, I want to reassign a Character, so that ownership can change when needed.
5. As a GM, I want to leave a Character unassigned, so that it can be prepared before a Player is chosen.
6. As a Player, I want to own multiple Characters in a Game, so that I can switch between them.
7. As a Player, I want to select an owned Character in my Game, so that I can use its belongings and Spellbooks.
8. As a Player, I want to switch my selected Character, so that I can use another of my eligible Characters.
9. As a Player, I want to remain in a Game without a selected Character, so that selection is optional.
10. As a Player, I want to see only my selected Character's personal belongings and Spellbooks, so that the active Character is unambiguous.
11. As a Player, I want selection limited to my Characters in the current Game, so that another Player's Character or a Character from another Game is not selected.
12. As a Player, I want the selected Character to use the Game's System, so that its equipment belongs in the right rules context.
13. As a GM, I want every Character to belong to one Game, so that its possessions have a clear home.
14. As a Player, I want my Character to receive exactly one Inventory automatically, so that carried belongings always have a home.
15. As a Player, I want to track optional carrying capacity on my Inventory, so that I can manage encumbrance when needed.
16. As a GM, I want creatures to have no automatic Inventory, so that only player Characters receive one.
17. As a GM, I want to prepare a Loot Store named for a creature, so that I can represent its belongings when useful.
18. As a Player, I want multiple personal Stashes for my Character, so that I can keep belongings at different places.
19. As a Player, I want multiple party Stashes, so that shared belongings can be kept in different places.
20. As a Player, I want a Stash to have an optional location description, so that I can remember where it is.
21. As a Player, I want to see my selected Character's Stashes, so that I can find its stored belongings.
22. As a Player, I want to see party Stashes even when I have no Character selected, so that shared belongings remain visible.
23. As a GM, I want to see all Stores and personal Character information in my Game, so that I can manage play.
24. As a GM, I want to create Loot for any purpose, so that I can prepare belongings even when they are not treasure.
25. As a GM, I want an optional location reminder on Loot, so that I know where it belongs in the fiction.
26. As a GM, I want new Loot hidden from Players, so that I can prepare it before revealing it.
27. As a GM, I want to reveal Loot to all Players in the Game, so that they can see what is available.
28. As a Player, I want newly revealed Loot to pop up on my device, so that I notice it during play.
29. As a Player, I want to see revealed Loot without selecting a Character, so that I can inspect shared information.
30. As a Player, I want to take items or Currency from an accessible Stash or visible Loot into my selected Character's Inventory, so that my Character carries them.
31. As a Player, I want to put items or Currency from my selected Character's Inventory into an accessible Stash or visible Loot, so that they remain where I leave them.
32. As a Player, I want belongings I leave in visible Loot to remain there, so that I can return for them.
33. As a Player without a selected Character, I want to select one before moving belongings into an Inventory, so that there is a clear destination.
34. As a GM, I want to transfer belongings between any Stores in my Game, so that I can manage possessions and prepared Loot.
35. As a Player, I want transfers to stay within one Game, so that belongings do not accidentally cross game boundaries.
36. As a Player, I want to move part of an item stack, so that I can share a quantity without duplicating or losing items.
37. As a Player, I want a container item to move with its contents, so that my belongings remain together.
38. As a Player, I want nested containers to keep their contents and relationships during a transfer, so that I do not have to reorganize them.
39. As a Player, I want Currency to move with the same care as items, so that my balances remain correct.
40. As a Player, I want unknown Currency denominations retained, so that unsupported rules do not silently erase my belongings.
41. As a GM, I want to mark a Character dead without deleting it, so that its record and belongings remain available.
42. As a Player, I want to select my dead Character, so that I can still inspect its personal information.
43. As a GM, I want to decide manually what happens to a dead Character's belongings, so that death does not move or reveal them automatically.
44. As a GM, I want to be warned if a Character being deleted has items or Currency in its Inventory or personal Stashes, so that I can decide what to preserve.
45. As a GM, I want to move all those belongings into existing or newly created Loot before deleting the Character, so that others can later collect them.
46. As a GM, I want newly created destination Loot to start hidden, so that I choose when to reveal it.
47. As a GM, I want to confirm deletion of belongings instead of moving them, so that I can discard things the group no longer needs.
48. As a GM, I want personal Stashes removed with their deleted Character while party Stashes remain, so that ownership stays meaningful.
49. As a GM, I want failed transfers or failed preservation during deletion to leave belongings intact, so that a partial operation cannot lose them.
50. As a Player, I want the equipment interface to pair my Inventory with another Store, so that taking and depositing belongings fits the table workflow.

## Implementation Decisions

- Use the glossary's domain vocabulary: Player and Profile are synonymous local identities; Character and PC are synonymous; Inventory, Stash, and Loot are kinds of Store. Loot may be prepared for purposes beyond treasure.
- Preserve the trusted-LAN model: Profiles are local labels, not authenticated accounts. Visibility and role-based interaction are application behavior, not confidentiality or protection against direct API access; authentication and game-level authorization are not part of this work.
- Model explicit Player membership in a Game. Selection is optional per Player and Game, and may switch between Characters owned by that Player in that Game. A Character belongs to exactly one Game and therefore uses its System. Only the GM manages Character assignment and reassignment.
- The GM sees everything in their Game. A Player's personal view is limited to the selected Character's Inventory, personal Stashes, and Spellbooks; party Stashes and revealed Loot are visible to all Players in the Game even without a selection.
- Replace the current separate Inventory and Stash storage structures with a unified, game-scoped Store model and a single Store relation for each stored item. A container item is distinct from a Store and remains an item-level nesting relationship.
- Automatically create exactly one Inventory per Character; ensure it belongs to that Character and Game. A creature does not receive an Inventory. Track optional carrying capacity only for Inventories.
- A Stash belongs either to one Character or to the party, and has an optional free-text location. Permit multiple personal Stashes per Character and multiple party Stashes per Game; do not impose the older single-party-Stash proposal.
- Loot is GM-prepared, has an optional free-text location as a GM reminder, and defaults to hidden. Revealing it makes it visible to all Players in the Game and triggers an automatic popup on their connected devices. The precise popup design, interaction, and reconnect behavior remain for the UI phase; do not silently drop the reveal requirement.
- A Player may move items and Currency in either direction between their selected Character's Inventory and an accessible personal or party Stash or visible Loot. Player-facing flows do not offer direct transfers between non-Inventory Stores; the GM may transfer between any Stores within the Game. Selection and role restrictions must not be described as security boundaries.
- Preserve transfer integrity: same-Game destinations, positive quantities, valid container destinations, no container cycles, correct split stacks, nested contents moving with the container, and atomic updates. Track Currency at Store level for now, not inside individual container items.
- Preserve existing Currency protections: nonnegative safe whole-number balances, system-supported denomination checks for ordinary edits and transfers, guarded updates and conflict detection, no silent removal or alteration of unsupported denominations, and atomic transfers. Character deletion preservation must not silently discard unsupported balances; if they cannot be preserved safely, report failure and leave the Character and belongings intact.
- A dead flag records Character death without deleting the Character or preventing its selection. Setting the flag does not move belongings or reveal Loot; only the GM deletes Characters.
- Before deleting a Character, identify items and Currency in its Inventory and every personal Stash. If belongings exist, warn and offer either moving all of them to existing Loot or newly created hidden Loot in the same Game, or explicitly confirming their deletion. Preserve nested contents when moving; on successful deletion remove the Character's Inventory and personal Stashes, but not party Stashes. A failed preservation or deletion must not partially move or erase belongings.
- The intended Player equipment workflow has the selected Character's Inventory on the left and another accessible Store on the right. Detailed interface design is deferred; the current frontend is a placeholder.
- The baseline database contains disposable test data. Update the baseline schema directly; do not add compatibility migrations, backfills, or data-preservation code for old test databases. Update affected server operations, frontend domain helpers, tests, and existing documentation to match the new model.

## Testing Decisions

- Test observable behavior at the highest practical existing boundary, rather than mirroring internal implementation. Use temporary databases and synthetic data; existing transfer, guarded-update, schema, and encounter integration tests are prior art.
- Exercise Game membership, Character assignment and selection, same-Game/System constraints, automatic Inventory creation, Stash ownership, visibility defaults, death, and deletion through application operation and persistence boundaries. Verify cross-Game and wrong-owner cases as well as successful flows.
- Exercise item and Currency transfers, nested containers, split stacks, same-Game checks, concurrent or conflicting changes, and failed operations without loss or duplication. Cover supported and unsupported denominations and guarded balance updates.
- Test the Player-view behavior for no selection, switching Characters, personal and party Stashes, hidden and revealed Loot, and the GM's complete view. Test that revealing Loot produces a realtime event for connected Players in the Game.
- When the new interface exists, use browser-level tests to verify the split-screen transfer workflow and automatic Loot popup on connected Player devices, including a Player without a selected Character. Exact popup presentation is a later UI design decision.
- Cover deletion with no belongings, items and Currency across multiple personal Stores, nested containers, existing and new Loot destinations, explicit discard, failures, and unaffected party Stashes.

## Out of Scope

- Authentication, authorization, and making UI-hidden data inaccessible to other devices on the trusted LAN.
- Detailed visual design or rebuilding the full frontend in this specification; the Loot popup and split-screen workflow remain requirements for that future interface.
- Tracking Currency inside container items or calculating party totals.
- Automatic transfers, Loot creation, or deletion on Character death.
- Automatically generating an Inventory for creatures, tracking every unclaimed mundane item, and introducing a separate managed world-location model.
- Migration of existing disposable test data, compatibility backfills, and runtime plugins.

## Further Notes

- The current implementation has separate Inventories and Stashes, no explicit Game membership or selected-Character model, and a placeholder frontend. The agreed model is a target, not a claim that these behaviors already exist.
- This specification supersedes the older handoff's proposed Store kinds and single-party-Store limit. Preserve other relevant handoff constraints, including transaction and Currency integrity.
- Location text is descriptive; it does not determine Store visibility. Whether a Player tracks a particular mundane item is a table decision.
