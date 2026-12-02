# Player and GM views

This package applies the Player/GM display rules and the Player-facing transfer
choices from the player-stores specification. It reads the unified `stores`
collection, `game_memberships`, `games`, `characters`, `spellbooks` and
`spellbook_spells`. It delegates the actual item and Currency moves to
`server/transfers` after checking the role and selected Character.

These are trusted-LAN interaction rules, not authentication or confidentiality
boundaries.

## Integration

Register the routes inside the existing `OnServe` hook before the static
frontend catch-all:

```go
import "olise/playerview"

// inside app.OnServe().BindFunc(...)
playerview.RegisterRoutes(e)
```

Routes:

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/olise/playerview/view` | Player or GM view; body `{game, profile, role}` |
| POST | `/api/olise/playerview/choices` | Available transfer choices for the role/profile |
| POST | `/api/olise/playerview/transfers/item` | Role/selection-checked item transfer |
| POST | `/api/olise/playerview/transfers/coins` | Role/selection-checked Currency transfer |
| POST | `/api/olise/playerview/loot` | GM prepares hidden Loot |
| POST | `/api/olise/playerview/loot/reveal` | GM reveals Loot and triggers realtime |

`role` is `player` or `gm`. A Player role requires a membership in the Game; a
GM role requires the profile to equal `games.gm_profile`. The GM can transfer
between any two Stores in the Game. A Player transfer must involve the selected
Character's Inventory on exactly one side and an accessible personal Stash,
party Stash, or revealed Loot on the other.

Role validation, current selection, current source Store, destination
visibility, and the delegated item/Currency write all run inside one
transaction. The checks therefore cannot go stale between authorization and
the transfer commit; a selection, GM, source Store, or Loot visibility change
that wins the race makes the whole transfer fail without moving anything.

## Realtime reveal contract

Revealing Loot saves that `stores` record with `kind = "loot"` and
`visible = true`. PocketBase's normal record realtime broadcast is the event
mechanism; no parallel websocket protocol is introduced.

Clients subscribe through the normal PocketBase realtime endpoint to
`stores/*` (or `stores/<lootId>`). On reveal they receive:

```json
{
  "name": "stores/*",
  "data": {
    "action": "update",
    "record": {
      "id": "<loot id>",
      "game": "<game id>",
      "kind": "loot",
      "visible": true
    }
  }
}
```

The Loot popup condition is:

1. event action is `update`, and
2. `record.game` is the client's current Game, and
3. `record.kind` is `loot`, and
4. `record.visible` is `true`, and
5. the client saw the Store as hidden before the update (so reconnect or an
   initial snapshot does not pop up old Loot).

The exact popup presentation and reconnect/deduplication behaviour remain a UI
decision. Because the topic is a collection subscription, other Game clients
can receive the same event; clients filter by `game`. That filtering is display
behaviour, not access control.

GM validation and the hidden-to-visible transition also run in one transaction.
Revealing already-visible Loot is a no-op and does not broadcast a second update,
so clients see at most one reveal event for one transition.

## Tests

`go -C server test ./playerview` runs against temporary migrated databases.
