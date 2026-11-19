// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { Core } from 'cytoscape'

import { EdgeDetail, GraphLegend, UnresolvedDetail, graphEdgeElements, hasRootNodes, layoutOptions, registerGraphSelection } from './graph_page'
import { graphNodeClassNames, matchedSinkKeyword, sinkKeywordList } from '../graph_sink_keywords'
import type { GraphResponse } from '../features/graph/types'

afterEach(cleanup)

describe('GraphPage edge details', () => {
  it('uses the selected node kind as custom hierarchy roots when available', () => {
    expect(hasRootNodes([{ kind: 'function' }, { kind: 'contract' }], 'contract')).toBe(true)
    expect(hasRootNodes([{ kind: 'function' }, { kind: 'route' }], 'route')).toBe(true)
    expect(hasRootNodes([{ kind: 'function' }, { kind: 'route' }], 'contract')).toBe(false)
  })

  it('keeps the default hierarchy separate from the contract-root custom layout', () => {
    expect(layoutOptions('breadthfirst')).toMatchObject({ name: 'breadthfirst' })
    expect(layoutOptions('breadthfirst', 'contract')).not.toHaveProperty('roots')
    expect(layoutOptions('custom', 'contract')).toMatchObject({ name: 'breadthfirst', roots: 'node[kind = "contract"]', spacingFactor: 1 })
    expect(layoutOptions('custom', 'route')).toMatchObject({ name: 'breadthfirst', roots: 'node[kind = "route"]', spacingFactor: 1 })
    expect(layoutOptions('custom', 'contract', false)).toMatchObject({ fit: false, spacingFactor: 1 })
  })

  it('keeps force-directed layout positions deterministic', () => {
    expect(layoutOptions('cose')).toMatchObject({ name: 'cose', randomize: false })
  })

  it('keeps graph legend details behind the help trigger', () => {
    render(<GraphLegend />)
    expect(screen.getByRole('button', { name: 'Show graph guide' })).toBeTruthy()
    const tooltip = screen.getByRole('tooltip')
    expect(tooltip.textContent).toContain('Function')
    expect(tooltip.textContent).toContain('Type')
    expect(tooltip.textContent).toContain('Contract')
    expect(tooltip.textContent).not.toContain('Class')
    expect(tooltip.textContent).not.toContain('Route')
    expect(tooltip.querySelectorAll('.legend-node')).toHaveLength(9)
    expect(tooltip.textContent).toContain('UNRS unresolved node')
    expect(tooltip.textContent).toContain('Potential high-risk sink')
  })

  it('marks only function and method nodes whose searchable fields match deduplicated sink keywords', () => {
    const functionNode = { id: 'fn', name: 'exec', kind: 'function', file_path: 'main.go', start_line: 1, language: 'go' }
    const methodNode = { id: 'method', name: 'Do', qual_name: 'http.Client.Do', kind: 'method', file_path: 'main.go', start_line: 2, language: 'go' }
    const importPathNode = { id: 'import', name: 'Run', kind: 'function', file_path: 'main.go', start_line: 4, language: 'go', node_meta: { import_path: 'OS/EXEC' } }
    const typeNode = { id: 'type', name: 'exec', kind: 'type', file_path: 'main.go', start_line: 3, language: 'go' }
    expect(matchedSinkKeyword(functionNode)).toBe('exec')
    expect(matchedSinkKeyword(methodNode)).toBe('httpclientdo')
    expect(matchedSinkKeyword(importPathNode)).toBe('osexec')
    expect(matchedSinkKeyword(typeNode)).toBeUndefined()
    expect(graphNodeClassNames(functionNode)).toContain('potential-sink-node')
    expect(graphNodeClassNames(typeNode)).not.toContain('potential-sink-node')
    expect(sinkKeywordList().length).toBe(new Set(sinkKeywordList()).size)
  })

  const graph: GraphResponse = {
    nodes: [], truncated: false,
    edges: [
      { from: 'caller', to: 'middle', kind: 'calls', confidence: 0.9 },
      { from: 'middle', to: 'sink', kind: 'arg_of' },
    ],
  }

  it('adds a confidence label to every loaded graph edge', () => {
    const elements = graphEdgeElements(graph, (kind) => kind.toUpperCase(), 'unknown')
    expect(elements[0].classes).toContain('confidence-high')
    expect(elements[1].classes).toContain('confidence-unknown')
    expect(elements.map((element) => element.data.label)).toEqual(['CALLS · 90%', 'ARG_OF · unknown'])
  })

  it('marks unresolved edges for boundary styling without changing their endpoint ID', () => {
    const elements = graphEdgeElements({ ...graph, edges: [{ from: 'caller', to: 'unrs', kind: 'depends_on_module', state: 'unresolved' }] }, (kind) => kind, 'unknown')
    expect(elements[0].data.target).toBe('unrs')
    expect(elements[0].classes).toContain('confidence-unknown')
    expect(elements[0].classes).toContain('unresolved-edge')
  })

  it('routes Cytoscape node and edge taps to the correct selection', () => {
    const handlers = new Map<string, (event: { target: { id: () => string; data: (key: string) => unknown } }) => void>()
    const cy = { on: (_event: string, selector: string, handler: (event: never) => void) => { handlers.set(selector, handler as never); return cy } } as unknown as Core
    const selectedNodes: string[] = []
    const selectedEdges: string[] = []
    registerGraphSelection(cy, graph, (id) => selectedNodes.push(id), (edge) => selectedEdges.push(edge.to))

    handlers.get('node')?.({ target: { id: () => 'caller', data: () => undefined } })
    handlers.get('edge')?.({ target: { id: () => 'e-1', data: () => 1 } })
    expect(selectedNodes).toEqual(['caller'])
    expect(selectedEdges).toEqual(['sink'])
  })

  it('does not open a source view for a view-only unresolved boundary node', () => {
    const boundaryGraph: GraphResponse = {
      nodes: [{ id: 'unrs', name: 'UNRS: example.com/missing', kind: 'unresolved_target', file_path: '', start_line: 0, language: 'go', view_only: true }],
      edges: [], truncated: false,
    }
    const handlers = new Map<string, (event: { target: { id: () => string; data: (key: string) => unknown } }) => void>()
    const cy = { on: (_event: string, selector: string, handler: (event: never) => void) => { handlers.set(selector, handler as never); return cy } } as unknown as Core
    const selectedNodes: string[] = []
    registerGraphSelection(cy, boundaryGraph, (id) => selectedNodes.push(id), () => undefined)
    handlers.get('node')?.({ target: { id: () => 'unrs', data: () => undefined } })
    expect(selectedNodes).toEqual([])
  })

  it('routes a view-only unresolved node to its candidate evidence', () => {
    const boundaryGraph: GraphResponse = {
      nodes: [{ id: 'unrs', name: 'UNRS: Write', kind: 'unresolved_target', file_path: '', start_line: 0, language: 'go', view_only: true }],
      edges: [{ from: 'caller', to: 'unrs', kind: 'calls', candidate_node_ids: ['NODE::http::Write'], candidate_evidence: [{ candidate_id: 'NODE::http::Write', supports: [{ match_type: 'method_name_arity', reason: 'resolve_api_method_name_arity' }] }] }], truncated: false,
    }
    const handlers = new Map<string, (event: { target: { id: () => string; data: (key: string) => unknown } }) => void>()
    const cy = { on: (_event: string, selector: string, handler: (event: never) => void) => { handlers.set(selector, handler as never); return cy } } as unknown as Core
    let selected: { id: string; edges: number } | undefined
    registerGraphSelection(cy, boundaryGraph, () => undefined, () => undefined, (id, edges) => { selected = { id, edges: edges.length } })
    handlers.get('node')?.({ target: { id: () => 'unrs', data: () => undefined } })
    expect(selected).toEqual({ id: 'unrs', edges: 1 })
    const selectedCandidate: string[] = []
    render(<UnresolvedDetail id="unrs" edges={boundaryGraph.edges} onCandidate={(id) => selectedCandidate.push(id)} />)
    expect(screen.getAllByText('NODE::http::Write')).toHaveLength(2)
    fireEvent.click(screen.getAllByText('NODE::http::Write')[0])
    expect(selectedCandidate).toEqual(['NODE::http::Write'])
  })

  it('shows confidence and resolution evidence for a selected edge', () => {
    render(<EdgeDetail edge={{
      from: 'caller', to: 'callee', kind: 'calls', source: 'resolver',
      file_path: 'main.go', line: 12, origin: 'ast_inferred', confidence: 0.7,
		confidence_source: 'origin_policy', state: 'potential', alias: 'exec',
      vias: ['binding', 'catalog'], cross_repo: true,
      resolver_reason: 'ambiguous_candidates', semantic_source: 'module_identity',
      candidate_node_ids: ['module-a', 'module-b'], candidate_evidence: [{ candidate_id: 'module-a', supports: [{ match_type: 'module_identity', reason: 'same scope' }] }],
    }} />)

    expect(screen.getByText('70%')).toBeTruthy()
    expect(screen.getByText('ast_inferred')).toBeTruthy()
    expect(screen.getByText('origin_policy')).toBeTruthy()
    expect(screen.getByText('main.go:12', { selector: 'dd' })).toBeTruthy()
    expect(screen.getByText('binding → catalog')).toBeTruthy()
    expect(screen.getAllByText('module-a')).toHaveLength(2)
    expect(screen.getByText('ambiguous_candidates')).toBeTruthy()
    expect(screen.getByText('module_identity')).toBeTruthy()
  })
})
