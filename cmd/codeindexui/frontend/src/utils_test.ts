import { describe, expect, it } from 'vitest'

import type { GraphNode } from './features/graph/types'
import { edgeEndpointLabel, formatBytes, formatNumber, nodeLabel, unrsNodeLabel } from './utils'


describe('formatBytes', () => {
  it.each([
    [12, '12 B'], [1024, '1.0 KB'], [1536, '1.5 KB'], [1024 * 1024, '1.00 MB'],
  ])('formats %d bytes', (value, expected) => expect(formatBytes(value)).toBe(expected))
})

describe('display helpers', () => {
  it('formats numbers and graph node labels', () => {
    const node = { id: 'n1', name: 'run', qual_name: 'pkg.run' } as GraphNode
    expect(formatNumber(1200)).toBe((1200).toLocaleString())
    expect(formatNumber()).toBe('0')
    expect(nodeLabel(node)).toBe('pkg.run')
    expect(nodeLabel({ ...node, qual_name: '' })).toBe('run')
  })

  it('formats resolved and unresolved endpoint identifiers for tables', () => {
    const resolvedID = 'NODE::[function]::[Run]::[main.go]::[1]::[0]::[QualName:pkg.Run]::[PkgName:pkg]'
    const unresolvedID = 'UNRS::[function]::[Println]::[]::[0]::[0]::[PkgName:fmt]'
    expect(edgeEndpointLabel(resolvedID)).toBe('pkg.Run')
    expect(edgeEndpointLabel(unresolvedID)).toBe('fmt.Println')
    const unresolvedNode = { id: unresolvedID, name: 'UNRS: Println', kind: 'function', file_path: '', start_line: 0, language: 'go' }
    expect(unrsNodeLabel(unresolvedNode)).toBe('fmt.Println')
    expect(nodeLabel(unresolvedNode)).toBe('fmt.Println')
  })

})
