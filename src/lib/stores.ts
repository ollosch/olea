import type { Balances } from './currency.ts'

export const storeKinds = ['inventory', 'stash', 'loot'] as const
export type StoreKind = (typeof storeKinds)[number]

export type StoreRecord = {
  id: string
  game: string
  kind: StoreKind
  character?: string | null
  name?: string
  location?: string | null
  notes?: string | null
  capacity?: number
  capacity_known?: boolean
  balances?: Balances | null
  visible?: boolean
}

export type StoreContext = {
  game?: string
  isGameMaster?: boolean
  selectedCharacterId?: string | null
}

export function inventoryForCharacter<T extends StoreRecord>(stores: readonly T[], characterId: string | null | undefined): T | null {
  if (!characterId) return null
  return stores.find((store) => store.kind === 'inventory' && store.character === characterId) ?? null
}

export function isPartyStash(store: StoreRecord): boolean {
  return store.kind === 'stash' && !store.character
}

export function isRevealedLoot(store: StoreRecord): boolean {
  return store.kind === 'loot' && store.visible === true
}

export function isPlayerAccessibleStore(store: StoreRecord, selectedCharacterId: string | null | undefined): boolean {
  if (store.kind === 'loot') return store.visible === true
  if (store.kind === 'stash' && !store.character) return true
  return Boolean(selectedCharacterId) && store.character === selectedCharacterId
}

export function playerVisibleStores<T extends StoreRecord>(stores: readonly T[], context: StoreContext = {}): T[] {
  const inGame = (store: StoreRecord) => !context.game || store.game === context.game
  if (context.isGameMaster) return stores.filter(inGame)
  const selected = context.selectedCharacterId ?? ''
  return stores.filter((store) => inGame(store) && isPlayerAccessibleStore(store, selected))
}

export function transferBlockReason(source: StoreRecord, destination: StoreRecord, context: StoreContext = {}): string | null {
  if (source.id === destination.id) return 'Choose two different Stores.'
  if (source.game !== destination.game) return 'Stores must belong to the same Game.'
  if (context.isGameMaster) return null
  const selected = context.selectedCharacterId ?? ''
  if (!selected) return 'Select a Character before moving belongings.'
  const sourceIsInventory = source.kind === 'inventory' && source.character === selected
  const destinationIsInventory = destination.kind === 'inventory' && destination.character === selected
  if (sourceIsInventory === destinationIsInventory) return 'Player transfers must involve the selected Character’s Inventory.'
  const other = sourceIsInventory ? destination : source
  if (!isPlayerAccessibleStore(other, selected)) return 'That Store is not accessible to the selected Character.'
  return null
}

export function canTransferStores(source: StoreRecord, destination: StoreRecord, context: StoreContext = {}): boolean {
  return transferBlockReason(source, destination, context) === null
}

export function transferTargets<T extends StoreRecord>(stores: readonly T[], sourceId: string, context: StoreContext = {}): T[] {
  const source = stores.find((store) => store.id === sourceId)
  if (!source) return []
  return stores.filter((destination) => canTransferStores(source, destination, context))
}

export type PlayerTransferChoices<T extends StoreRecord> = {
  inventory: T | null
  stores: T[]
}

export function playerTransferChoices<T extends StoreRecord>(stores: readonly T[], selectedCharacterId: string | null | undefined): PlayerTransferChoices<T> {
  const inventory = inventoryForCharacter(stores, selectedCharacterId)
  if (!inventory) return { inventory: null, stores: [] }
  return {
    inventory,
    stores: transferTargets(stores, inventory.id, { selectedCharacterId }),
  }
}

export function inventoryCapacity(store: StoreRecord): number | null {
  return store.kind === 'inventory' && store.capacity_known ? store.capacity ?? 0 : null
}
