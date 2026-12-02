# Player and GM views

This package applies the Player/GM display rules and the Player-facing transfer
choices from the player-stores specification. It reads the unified `stores`
collection, `game_memberships`, `games`, `characters`, `spellbooks` and
`spellbook_spells`. It delegates the actual item and Currency moves to
`server/transfers` after checking the role and selected Character.

These are trusted-LAN interaction rules, not authentication or confidentiality
boundaries.

## Integration

HTTP adaptation now lives in `server/transport`. `main.go` registers the domain
routes inside `OnServe` before the static frontend catch-all:

```go
import "olise/transport"

// inside app.OnServe().BindFunc(...)
transport.RegisterRoutes(e)
```

`transport.RegisterRoutes` binds the playerview operations to the routes below;
`playerview` itself is a domain package and no longer owns HTTP routes.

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

PocketBase's realtime subscription endpoint accepts arbitrary topic strings in
addition to collection topics (`realtimeSetSubscriptions` in
`apis/realtime.go`), and the app subscription broker can deliver custom
`subscriptions.Message` values. We use one dedicated reveal topic per Game
instead of overloading the generic `stores` record update.

Topic: `olise:game:<gameId>:loot-reveal` (`playerview.LootRevealTopic`).

Client subscription and popup condition:

```js
pb.realtime.subscribe(`olise:game:${gameId}:loot-reveal`, (event) => {
  if (event.type === "loot.revealed" && event.game === gameId) {
    showLootPopup(event.loot);
  }
});
```

After a hidden-to-visible transition commits, the server sends this message to
clients subscribed to that Game's topic. The SSE event name is the exact
subscription topic, as required by the PocketBase JS SDK's EventSource
listeners. Payload:

```json
{
  "type": "loot.revealed",
  "game": "<game id>",
  "loot": {
    "id": "<loot id>",
    "game": "<game id>",
    "kind": "loot",
    "name": "Surprise cache",
    "location": "Cave",
    "visible": true,
    "balances": {"gp": 4},
    "items": []
  }
}
```

`loot` uses the same `StoreView` shape as the view route, including contents, so
a client can show the popup without ever having seen the hidden Store. A Player
with no selected Character can subscribe and receive the event; selection is
not involved.

Game isolation is server-side: only clients subscribed to
`olise:game:<gameId>:loot-reveal` receive that Game's event. This is a
trusted-LAN delivery rule, not authentication or a confidentiality boundary.
Delivery targets currently connected subscribers; this change adds no durable
replay. Reconnect/backfill presentation remains a UI decision.

Only the explicit reveal operation broadcasts this event. Unrelated Store
updates, direct edits that flip some other Store to `visible`, and repeated
reveals of already-visible Loot do not emit a `loot.revealed` message. The
normal PocketBase `stores` record update still fires and is useful for
refreshing views, but it is not the popup trigger.

GM validation and the hidden-to-visible transition run in one transaction.
Revealing already-visible Loot is a no-op, so clients see at most one reveal
event per transition.

## Tests

`go -C server test ./playerview` runs against temporary migrated databases.
