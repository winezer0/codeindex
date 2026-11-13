import type { Core } from 'cytoscape'

export type GraphPosition = { x: number; y: number }

const graphPositionsStoragePrefix = 'codeindexui.graph.positions.v3.'
const maxStoredGraphPositions = 10000
type PositionSet = 'current' | 'baseline'

// graphPositionScopeKey isolates coordinates by the active analysis scope.
export function graphPositionScopeKey(contextKey: string, packageFilter: string): string {
  return `${contextKey || 'default'}|${packageFilter || '*'}`
}

// graphPositionTopologyKey identifies the graph that was open when a baseline was created.
export function graphPositionTopologyKey(nodeIDs: string[], edges: string[]): string {
  return `${hash([...nodeIDs].sort().join('|'))}-${hash([...edges].sort().join('|'))}`
}

// initialGraphPositions creates stable positions for nodes that have not been seen before.
export function initialGraphPositions(nodeIDs: string[]): Map<string, GraphPosition> {
  const sortedIDs = [...nodeIDs].sort()
  const columns = Math.max(1, Math.ceil(Math.sqrt(sortedIDs.length)))
  return new Map(sortedIDs.map((nodeID, index) => [nodeID, {
    x: (index % columns) * 140,
    y: Math.floor(index / columns) * 100,
  }]))
}

// hasCompleteGraphPositions reports whether preset can restore every visible node.
export function hasCompleteGraphPositions(nodeIDs: string[], positions: Map<string, GraphPosition>): boolean {
  return nodeIDs.every((nodeID) => positions.has(nodeID))
}

// readGraphPositions restores coordinates for the current browser session.
export function readGraphPositions(scopeKey: string, set: PositionSet = 'current'): Map<string, GraphPosition> {
  try {
    const raw = sessionStorage.getItem(storageKey(scopeKey, set))
    const parsed = raw ? JSON.parse(raw) as Record<string, GraphPosition> : {}
    return new Map(Object.entries(parsed).filter(([, position]) => Number.isFinite(position?.x) && Number.isFinite(position?.y)))
  } catch {
    return new Map()
  }
}

// writeGraphPositions persists visible coordinates while retaining positions hidden by filters.
export function writeGraphPositions(scopeKey: string, cy: Core, set: PositionSet = 'current'): void {
  try {
    const positions = readGraphPositions(scopeKey, set)
    cy.nodes().forEach((node) => {
      const position = node.position()
      positions.set(node.id(), { x: roundPosition(position.x), y: roundPosition(position.y) })
    })
    const entries = Array.from(positions.entries()).slice(-maxStoredGraphPositions)
    sessionStorage.setItem(storageKey(scopeKey, set), JSON.stringify(Object.fromEntries(entries)))
  } catch {
    // Ignore private-mode or quota errors; Cytoscape still keeps in-memory positions.
  }
}

function storageKey(scopeKey: string, set: PositionSet): string {
  return `${graphPositionsStoragePrefix}${set}.${hash(scopeKey)}`
}

function hash(value: string): string {
  let result = 2166136261
  for (let index = 0; index < value.length; index += 1) result = Math.imul(result ^ value.charCodeAt(index), 16777619)
  return (result >>> 0).toString(36)
}

function roundPosition(value: number): number {
  return Math.round(value * 10) / 10
}
