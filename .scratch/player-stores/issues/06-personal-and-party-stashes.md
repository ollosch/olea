# 06: Create personal and party Stashes

**What to build:** Let Characters and the party keep belongings in multiple Stashes, each optionally described by a location.

**Blocked by:** 05 — Complete the Store transition and automatic Inventories.

**Status:** done

- [x] A Stash belongs either to one Character in the same Game or to the party; multiple personal and multiple party Stashes are allowed.
- [x] Each Stash can hold items and Currency and has an optional free-text location; location does not determine visibility.
- [x] Items and Currency can be stored and retrieved using the unified transfer behavior; personal and party ownership remain distinguishable for Player views.
- [x] Integration tests cover multiple Stashes, ownership and Game consistency, and item and Currency persistence.

The parent specification is `../spec.md`. Player-facing visibility and transfer choices are completed in ticket 08.
