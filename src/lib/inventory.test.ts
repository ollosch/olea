import { itemsInStore, storedItemRows, type StoredItem } from './inventory.ts'

function assert(condition: unknown, message: string): asserts condition {
  if (!condition) throw new Error(message)
}

type Item = StoredItem & { notes?: string }
const items: Item[] = [
  { id: 'backpack', name: 'Backpack', container: '', store: 'store-a' },
  { id: 'pouch', name: 'Pouch', container: 'backpack', store: 'store-a' },
  { id: 'ration', name: 'Ration', container: 'pouch', notes: 'Salted', store: 'store-a' },
  { id: 'arrows', name: 'Arrows', container: '', store: 'store-a' },
  { id: 'relic', name: 'Relic', container: 'missing container', store: 'store-a' },
]

const all = storedItemRows(items)
assert(all.rows.map((row) => row.item.id).join(',') === 'arrows,backpack,pouch,ration,relic', 'name-sorted hierarchy rows should include roots and nested items')
assert(all.matched === 5 && all.total === 5, 'an empty query matches every item')
const ration = all.rows.find((row) => row.item.id === 'ration')!
assert(ration.depth === 2, 'nested depth should count containers')
assert(ration.location.join(' > ') === 'Backpack > Pouch', 'location should name the containers from outermost to parent')
assert(all.rows.find((row) => row.item.id === 'relic')!.depth === 0, 'a missing parent should be shown as a root')

const collapsed = storedItemRows(items, { collapsed: new Set(['backpack']) })
assert(collapsed.rows.map((row) => row.item.id).join(',') === 'arrows,backpack,relic', 'collapsing a container should hide its descendants')
assert(collapsed.rows.find((row) => row.item.id === 'backpack')!.expanded === false, 'collapsed containers report their state')
assert(collapsed.rows.find((row) => row.item.id === 'backpack')!.childCount === 1, 'child count includes hidden descendants')

const rations = storedItemRows(items, { query: 'ration' })
assert(rations.rows.map((row) => row.item.id).join(',') === 'backpack,pouch,ration', 'search should reveal matches and their ancestors')
assert(rations.matched === 1, 'search counts only matching items')
assert(storedItemRows(items, { query: 'pouch' }).rows.map((row) => row.item.id).join(',') === 'backpack,pouch,ration', 'search also matches container locations')
assert(storedItemRows(items, { query: 'salted', text: (item, location) => [item.name, item.notes ?? '', ...location].join(' ') }).matched === 1, 'custom search text can include notes')
assert(storedItemRows(items, { query: 'nothing here' }).rows.length === 0, 'an unmatched search shows no rows')

const collapsedSearch = storedItemRows(items, { query: 'ration', collapsed: new Set(['backpack', 'pouch']) })
assert(collapsedSearch.rows.length === 3, 'search expands collapsed ancestors')

const cyclic: Item[] = [
  { id: 'a', name: 'A', container: 'b', store: 'store-a' },
  { id: 'b', name: 'B', container: 'a', store: 'store-a' },
  { id: 'c', name: 'C', container: 'c', store: 'store-a' },
]
const cycleRows = storedItemRows(cyclic)
assert(cycleRows.rows.length === 3, 'cycles should still be listed once')
assert(new Set(cycleRows.rows.map((row) => row.item.id)).size === 3, 'cycle traversal should not duplicate items')

const stored: StoredItem[] = [
  { id: 'carried', name: 'Carried', container: '', store: 'inventory-a' },
  { id: 'stashed', name: 'Stashed', container: '', store: 'stash-party' },
  { id: 'nested', name: 'Nested', container: 'carried', store: 'inventory-a' },
]
assert(itemsInStore(stored, 'inventory-a').map((item) => item.id).join(',') === 'carried,nested', 'items keep one required store relation separate from container nesting')
assert(itemsInStore(stored, 'stash-party').map((item) => item.id).join(',') === 'stashed', 'items can belong to any unified store')
assert(itemsInStore(stored, '').length === 0, 'an empty store never matches items')

console.log('stored item hierarchy checks passed')
