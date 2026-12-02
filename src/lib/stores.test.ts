import {
  canTransferStores,
  inventoryCapacity,
  inventoryForCharacter,
  isPartyStash,
  isPlayerAccessibleStore,
  isRevealedLoot,
  playerTransferChoices,
  playerVisibleStores,
  transferBlockReason,
  transferTargets,
  type StoreRecord,
} from './stores.ts'

function assert(condition: unknown, message: string): asserts condition {
  if (!condition) throw new Error(message)
}

const stores: StoreRecord[] = [
  { id: 'inv-a', game: 'g1', kind: 'inventory', character: 'a', name: 'A inventory', capacity: 20, capacity_known: true, balances: { gp: 3 }, visible: true },
  { id: 'inv-b', game: 'g1', kind: 'inventory', character: 'b', name: 'B inventory', capacity_known: false, balances: { gp: 1 }, visible: true },
  { id: 'stash-a', game: 'g1', kind: 'stash', character: 'a', name: 'A stash', location: 'Inn', balances: {}, visible: true },
  { id: 'party', game: 'g1', kind: 'stash', name: 'Party stash', balances: {}, visible: true },
  { id: 'loot-shown', game: 'g1', kind: 'loot', name: 'Shown loot', visible: true },
  { id: 'loot-hidden', game: 'g1', kind: 'loot', name: 'Hidden loot', visible: false },
  { id: 'loot-other-game', game: 'g2', kind: 'loot', name: 'Other game loot', visible: true },
]
const byId = (id: string) => stores.find((store) => store.id === id)!
const ids = (entries: readonly StoreRecord[]) => entries.map((entry) => entry.id).join(',')

assert(inventoryForCharacter(stores, 'a')?.id === 'inv-a', 'each character resolves to their inventory')
assert(inventoryForCharacter(stores, 'missing') === null, 'a character without an inventory resolves to null')
assert(inventoryForCharacter(stores, '') === null, 'no selection has no inventory')

assert(isPartyStash(byId('party')), 'a stash without a character belongs to the party')
assert(!isPartyStash(byId('stash-a')), 'a personal stash is not a party stash')
assert(isRevealedLoot(byId('loot-shown')), 'revealed loot is player-visible')
assert(!isRevealedLoot(byId('loot-hidden')), 'hidden loot is not player-visible')

assert(ids(playerVisibleStores(stores, { game: 'g1', selectedCharacterId: 'a' })) === 'inv-a,stash-a,party,loot-shown', 'a selected character sees its inventory, personal stash, party stash and revealed loot')
assert(ids(playerVisibleStores(stores, { game: 'g1' })) === 'party,loot-shown', 'no selection still shows party stashes and revealed loot')
assert(ids(playerVisibleStores(stores, { game: 'g1', isGameMaster: true })) === 'inv-a,inv-b,stash-a,party,loot-shown,loot-hidden', 'the game master sees every store')
assert(!playerVisibleStores(stores, { game: 'g1', selectedCharacterId: 'a' }).some((store) => store.id === 'inv-b'), 'another character inventory stays hidden')
assert(!playerVisibleStores(stores, { game: 'g1', selectedCharacterId: 'a' }).some((store) => store.id === 'loot-hidden'), 'hidden loot stays hidden')

assert(inventoryCapacity(byId('inv-a')) === 20, 'known inventory capacity is exposed')
assert(inventoryCapacity(byId('inv-b')) === null, 'unknown inventory capacity is null')
assert(inventoryCapacity(byId('stash-a')) === null, 'capacity only applies to inventories')

assert(isPlayerAccessibleStore(byId('stash-a'), 'a'), 'the selected character personal stash is accessible')
assert(isPlayerAccessibleStore(byId('party'), 'a'), 'party stashes are accessible')
assert(isPlayerAccessibleStore(byId('loot-shown'), 'a'), 'revealed loot is accessible')
assert(!isPlayerAccessibleStore(byId('loot-hidden'), 'a'), 'hidden loot is not accessible')
assert(!isPlayerAccessibleStore(byId('inv-b'), 'a'), 'another character inventory is not accessible')

assert(canTransferStores(byId('inv-a'), byId('stash-a'), { selectedCharacterId: 'a' }), 'a player can move between the selected inventory and a personal stash')
assert(canTransferStores(byId('party'), byId('inv-a'), { selectedCharacterId: 'a' }), 'a player can move back from a party stash')
assert(canTransferStores(byId('inv-a'), byId('loot-shown'), { selectedCharacterId: 'a' }), 'a player can move into revealed loot')
assert(transferBlockReason(byId('party'), byId('loot-shown'), { selectedCharacterId: 'a' }) === 'Player transfers must involve the selected Character’s Inventory.', 'players cannot transfer between two non-inventory stores')
assert(transferBlockReason(byId('inv-a'), byId('loot-hidden'), { selectedCharacterId: 'a' }) === 'That Store is not accessible to the selected Character.', 'players cannot move into hidden loot')
assert(transferBlockReason(byId('inv-a'), byId('inv-b'), { selectedCharacterId: 'a' }) === 'That Store is not accessible to the selected Character.', 'players cannot move into another character inventory')
assert(transferBlockReason(byId('inv-a'), byId('party'), {}) === 'Select a Character before moving belongings.', 'players need a selected character to transfer')
assert(transferBlockReason(byId('inv-a'), byId('inv-a'), { selectedCharacterId: 'a' }) === 'Choose two different Stores.', 'a store cannot transfer to itself')
assert(transferBlockReason(byId('inv-a'), byId('loot-other-game'), { selectedCharacterId: 'a' }) === 'Stores must belong to the same Game.', 'transfers cannot cross games')
assert(canTransferStores(byId('inv-a'), byId('loot-hidden'), { isGameMaster: true }), 'the game master can move into hidden loot')
assert(canTransferStores(byId('party'), byId('loot-shown'), { isGameMaster: true }), 'the game master can move between non-inventory stores')
assert(!canTransferStores(byId('inv-a'), byId('loot-other-game'), { isGameMaster: true }), 'even the game master cannot cross games')

assert(ids(transferTargets(stores, 'inv-a', { selectedCharacterId: 'a' })) === 'stash-a,party,loot-shown', 'player transfer targets pair the inventory with accessible stores')
assert(ids(transferTargets(stores, 'party', { selectedCharacterId: 'a' })) === 'inv-a', 'from a party stash the only player target is the selected inventory')
assert(ids(transferTargets(stores, 'inv-a', { isGameMaster: true })) === 'inv-b,stash-a,party,loot-shown,loot-hidden', 'the game master targets every other store in the game')
const choices = playerTransferChoices(stores, 'a')
assert(choices.inventory?.id === 'inv-a', 'player equipment choices expose the selected inventory')
assert(ids(choices.stores) === 'stash-a,party,loot-shown', 'player equipment choices expose the other accessible stores')
assert(playerTransferChoices(stores, '').inventory === null && playerTransferChoices(stores, '').stores.length === 0, 'without a selection there are no equipment transfer choices')

console.log('store view and transfer checks passed')
