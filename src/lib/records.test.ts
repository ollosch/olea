import type { VersionedRecord } from './records.ts'

function assert(condition: unknown, message: string): asserts condition {
  if (!condition) throw new Error(message)
}

;(globalThis as unknown as { window: unknown }).window = { location: { origin: 'http://localhost' } }
const { guardedExpectedFields, guardedUpdate, isConflict } = await import('./records.ts')

type Store = VersionedRecord & { game: string; kind: 'inventory' | 'stash' | 'loot'; balances: Record<string, number>; capacity: number; capacity_known: boolean; name: string; location: string; notes: string; visible: boolean }
const store: Store = { id: 'store', updated: 'now', game: 'game', kind: 'inventory', balances: { gp: 2, old: 1 }, capacity: 12, capacity_known: true, name: 'Pack', location: 'Camp', notes: 'Keep', visible: true }
const expected = guardedExpectedFields('stores', store, { balances: { gp: 3, old: 1 } })
assert(expected.balances === store.balances, 'store edits guard the full unsupported-preserving balance snapshot')
assert(expected.capacity === 12 && expected.capacity_known === true, 'store edits guard capacity')
assert(expected.name === 'Pack' && expected.location === 'Camp' && expected.notes === 'Keep', 'store edits guard descriptive fields')

const item = { id: 'item', updated: 'now', store: 'store', container: '', quantity: 2, notes: '', weight: 1, weight_known: true, is_container: false }
const itemExpected = guardedExpectedFields('inventory_items', item, { quantity: 1 })
assert(itemExpected.store === 'store', 'item edits guard the single required store relation')
assert(!('inventory' in itemExpected) && !('stash' in itemExpected), 'item edits no longer guard retired relations')

let rejected = false
try {
  await guardedUpdate('stores', store, { kind: 'loot' })
} catch (error) {
  rejected = String(error).includes('Unsupported guarded field')
}
assert(rejected, 'structural store fields cannot be changed through the guarded update route')
assert(isConflict({ status: 409 }), 'a guarded compare-and-update conflict is recognised')
assert(!isConflict({ status: 500 }), 'server failures are not treated as conflicts')

console.log('guarded store edit checks passed')
