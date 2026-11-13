// @vitest-environment jsdom

import { afterEach, describe, expect, it } from 'vitest'

import { graphPositionScopeKey, hasCompleteGraphPositions, initialGraphPositions, readGraphPositions, writeGraphPositions } from './graph_positions'

afterEach(() => sessionStorage.clear())

describe('graph position persistence', () => {
  it('creates a scope independent of graph topology', () => {
    expect(graphPositionScopeKey('scope-1', 'pkg')).toBe('scope-1|pkg')
    expect(graphPositionScopeKey('', '')).toBe('default|*')
  })

  it('assigns deterministic positions by node ID', () => {
    expect(Array.from(initialGraphPositions(['b', 'a']).entries())).toEqual([
      ['a', { x: 0, y: 0 }],
      ['b', { x: 140, y: 0 }],
    ])
  })

  it('detects whether preset can restore all visible nodes', () => {
    const positions = initialGraphPositions(['a', 'b'])
    expect(hasCompleteGraphPositions(['b', 'a'], positions)).toBe(true)
    expect(hasCompleteGraphPositions(['a', 'c'], positions)).toBe(false)
  })

  it('retains coordinates for nodes hidden by a filter', () => {
    const scope = graphPositionScopeKey('scope-1', '')
    const firstGraph = { nodes: () => [
      { id: () => 'a', position: () => ({ x: 10.04, y: 20.06 }) },
      { id: () => 'b', position: () => ({ x: 30, y: 40 }) },
    ] }
    writeGraphPositions(scope, firstGraph as never)
    const secondGraph = { nodes: () => [
      { id: () => 'a', position: () => ({ x: 11, y: 21 }) },
    ] }
    writeGraphPositions(scope, secondGraph as never)
    expect(readGraphPositions(scope)).toEqual(new Map([
      ['a', { x: 11, y: 21 }],
      ['b', { x: 30, y: 40 }],
    ]))
  })

  it('keeps baseline coordinates separate from dragged coordinates', () => {
    const scope = graphPositionScopeKey('scope-1', 'topology')
    const graph = { nodes: () => [{ id: () => 'a', position: () => ({ x: 10, y: 20 }) }] }
    writeGraphPositions(scope, graph as never, 'baseline')
    const dragged = { nodes: () => [{ id: () => 'a', position: () => ({ x: 80, y: 90 }) }] }
    writeGraphPositions(scope, dragged as never)
    expect(readGraphPositions(scope, 'baseline').get('a')).toEqual({ x: 10, y: 20 })
    expect(readGraphPositions(scope).get('a')).toEqual({ x: 80, y: 90 })
  })
})
