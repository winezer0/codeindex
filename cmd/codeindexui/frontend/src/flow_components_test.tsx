// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { FlowDepthControl, FlowDiagnostics, FlowPathList, MultiNodePicker, Related, SourceCodePanel } from './flow_components'
import { FlowEndpointPicker } from './flow_endpoint_picker'
import type { FlowPath } from './features/flow/types'
import type { GraphNode } from './features/graph/types'

const node: GraphNode = {
  id: 'n1',
  name: 'handler',
  qual_name: 'api.handler',
  kind: 'function',
  file_path: 'main.go',
  start_line: 10,
  end_line: 14,
  language: 'go',
}
const sink: GraphNode = {
  id: 'n2',
  name: 'exec',
  qual_name: 'os.exec',
  kind: 'method',
  file_path: 'exec.go',
  start_line: 20,
  end_line: 24,
  language: 'go',
}

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

describe('flow components', () => {
  it('keeps search limits and evidence coverage in their respective query groups', () => {
    render(<FlowDiagnostics queries={[
      { profile: 'call', truncation: { truncated: true, reasons: ['max_depth', 'path_budget'] }, coverage_limited: false },
      { profile: 'taint', truncation: { truncated: false }, coverage_limited: true, gap_evidence: [{ id: 'missing', code: 'value_definition_missing', diagnostic: { code: 'value_definition_missing', file_path: 'main.go', line: 13 } }] },
    ]} />)
    expect(screen.queryByText('Search unfinished')).toBeNull()
    expect(screen.queryByText('Analysis coverage limited')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /Warnings and diagnostics/ }))
    const call = screen.getByRole('region', { name: 'Call-flow query' })
    const data = screen.getByRole('region', { name: 'Data-flow query' })
    expect(within(call).getByText('Search unfinished')).toBeTruthy()
    expect(call.textContent).toContain('maximum depth reached')
    expect(call.textContent).toContain('path budget exhausted')
    expect(within(call).queryByText('Analysis coverage limited')).toBeNull()
    expect(within(data).getByText('Analysis coverage limited')).toBeTruthy()
    expect(data.textContent).toContain('main.go:13')
    expect(within(data).queryByText('Search unfinished')).toBeNull()
  })

  it('preserves identical diagnostic identities across query profiles', () => {
    const gap = { id: 'same', code: 'callsite_missing' }
    render(<FlowDiagnostics queries={[
      { profile: 'call', truncation: { truncated: false }, coverage_limited: true, gap_evidence: [gap] },
      { profile: 'taint', truncation: { truncated: false }, coverage_limited: true, gap_evidence: [gap] },
    ]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Warnings and diagnostics (2 categories)' }))
    expect(screen.getAllByText('Analysis coverage limited')).toHaveLength(2)
    expect(screen.getAllByRole('region')).toHaveLength(2)
  })

  it('shows both limitations independently when they affect one data query', () => {
    render(<FlowDiagnostics queries={[{ profile: 'taint', truncation: { truncated: true, reasons: ['state_budget'] }, coverage_limited: true, gaps: ['value_definition_missing'] }]} />)
    fireEvent.click(screen.getByRole('button', { name: /Warnings and diagnostics/ }))
    expect(screen.getByText('Search unfinished')).toBeTruthy()
    expect(screen.getByText('Analysis coverage limited')).toBeTruthy()
  })

  it.each([
    [false, true, 'No propagation paths found; analysis coverage is limited'],
    [true, true, 'No propagation paths found; search unfinished and analysis coverage limited'],
  ] as const)('distinguishes empty data results for search=%s coverage=%s', (searchIncomplete, coverageLimited, title) => {
    render(<FlowPathList title="Data paths" evidenceKind="data" searchIncomplete={searchIncomplete} coverageLimited={coverageLimited} paths={[]} onSelect={() => undefined} />)
    expect(screen.getByText(title)).toBeTruthy()
  })

  it('does not turn a complete no-path outcome into a warning', () => {
    const { rerender, container } = render(<FlowDiagnostics queries={[{ profile: 'call', gaps: ['no_path'], gap_evidence: [{ id: 'empty', code: 'no_path' }], truncation: { truncated: false }, coverage_limited: false }]}  />)
    expect(container.textContent).toBe('')
    expect(screen.queryByRole('button', { name: /Warnings and diagnostics/ })).toBeNull()
    rerender(<FlowDiagnostics queries={[{ profile: 'call', gaps: ['no_path'], truncation: { truncated: false }, coverage_limited: false }]} pathCounts={{ verified: 0, candidate: 0 }} />)
    expect(screen.getByRole('status').textContent).toBe('Data propagation (shown paths): 0 verified, 0 candidate')
    expect(screen.queryByRole('button', { name: /Warnings and diagnostics/ })).toBeNull()
  })

  it('keeps missing call evidence distinct from exhausted context budgets', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', gaps: ['callsite_missing', 'value_context_budget'], truncation: { truncated: false }, coverage_limited: false }]}  />)
    fireEvent.click(screen.getByRole('button', { name: /Warnings and diagnostics \(2 categories\)/ }))
    expect(screen.getByRole('dialog').textContent).toContain('Call-site evidence missing')
    expect(screen.getByRole('dialog').textContent).toContain('Invocation context budget exhausted')
  })

  it('does not promote candidate propagation from a high resolution confidence', () => {
    const path: FlowPath = { nodes: [node, sink], edges: [], direction: 'forward', confidence: 0.9, state: 'resolved', classification: 'candidate' }
    render(<FlowPathList title="Data paths" paths={[path]} onSelect={() => undefined} />)
    expect(screen.getByText('90%')).toBeTruthy()
    expect(screen.getByText('Resolved')).toBeTruthy()
    expect(screen.getByText('Candidate')).toBeTruthy()
    expect(screen.queryByText('Verified')).toBeNull()
  })

  it('groups excluded accesses by location and preserves distinct contexts without warning counts', () => {
    const gap = { id: 'one', nature: 'normal_filter', code: 'access_value_flow_unproven', scope: 'root' as const, prefix_node_ids: ['sink', 'one'], boundary_edge: { from: 'NODE::field', to: 'NODE::function', kind: 'reads', file_path: 'main.go', line: 12 } }
    const { container } = render(<FlowDiagnostics queries={[{ profile: 'call', gap_evidence: [gap, gap, { ...gap, id: 'two', scope: 'pair' }], truncation: { truncated: false }, coverage_limited: false }]} pathCounts={{ verified: 0, candidate: 2 }} />)
    expect(screen.getByRole('status').textContent).toContain('2 candidate')
    expect(container.querySelector('code')).toBeNull()
    expect(screen.queryByRole('button', { name: /Warnings and diagnostics/ })).toBeNull()
    const button = screen.getByRole('button', { name: 'Diagnostics (2 filtered records)' })
    expect(button.className).not.toContain('flow-warning-button')
    fireEvent.click(button)
    const filtered = screen.getByText('Excluded access relations (2 records)').closest('details')!
    expect(filtered.open).toBe(false)
    expect(screen.getByText('Access relation normally excluded · main.go:12 · 2 contexts')).toBeTruthy()
    expect(filtered.querySelectorAll('code')).toHaveLength(1)
    expect(filtered.querySelectorAll('pre')).toHaveLength(1)
    expect(filtered.textContent).toContain('"prefix_node_ids"')
    expect(filtered.textContent).toContain('"scope": "pair"')
    fireEvent.click(screen.getAllByRole('button', { name: 'Close' })[1])
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('keeps actual gaps and truncation as warnings beside excluded access records', () => {
    const gap = { id: 'access', nature: 'normal_filter', code: 'access_value_flow_unproven', scope: 'root' as const, boundary_edge: { from: 'field', to: 'handler', kind: 'reads', file_path: 'exec.go', line: 34 } }
    render(<FlowDiagnostics queries={[{ profile: 'call', gaps: [gap.code, 'value_definition_missing'], gap_evidence: [gap], truncation: { truncated: true, reasons: ["path_budget"] }, coverage_limited: false }]} pathCounts={{ verified: 2, candidate: 0 }} />)
    fireEvent.click(screen.getByRole('button', { name: 'Warnings and diagnostics (2 categories)' }))
    expect(screen.getByRole('dialog').textContent).toContain('Gaps: Reaching value definition unavailable')
    expect(screen.getByText('Excluded access relations (1 records)')).toBeTruthy()
  })

  it('shows one access relation while preserving both query contexts', () => {
    const gap = { id: 'one', nature: 'evidence_missing', code: 'access_value_flow_unproven', scope: 'root' as const,
      prefix_node_ids: ['sink-one'], boundary_edge: { from: 'NODE::[field]::[URL]::[]::[0]::[0]::[QualName:net/http.Request.URL]', to: 'NODE::[function]::[execHandler]::[main.go]::[12]::[0]', kind: 'reads', file_path: 'main.go', line: 13 } }
    render(<FlowDiagnostics queries={[{ profile: 'call', coverage_limited: true, gaps: [gap.code], gap_evidence: [gap, { ...gap, id: 'two', prefix_node_ids: ['sink-two'] }], truncation: { truncated: false } }]} pathCounts={{ verified: 3, candidate: 0 }} />)
    expect(screen.getByRole('status').textContent).not.toContain('Access record lacks value propagation evidence')
    fireEvent.click(screen.getByRole('button', { name: 'Warnings and diagnostics (1 categories)' }))
    const dialog = screen.getByRole('dialog')
    expect(screen.getByText('Access record lacks value propagation evidence · main.go:13 · 2 contexts')).toBeTruthy()
    expect(screen.queryByText('Gaps: Access record lacks value propagation evidence')).toBeNull()
    expect(screen.getByText('reads: net/http.Request.URL → execHandler')).toBeTruthy()
    expect(dialog.querySelectorAll('code')).toHaveLength(1)
    expect(dialog.querySelectorAll('pre')).toHaveLength(1)
    expect(dialog.textContent).toContain('"sink-one"')
    expect(dialog.textContent).toContain('"sink-two"')
    expect(dialog.textContent).toContain('does not indicate a vulnerability or invalidate verified paths')
  })

  it('does not merge different accessed fields at the same location', () => {
    const gap = { id: 'one', code: 'access_value_flow_unproven', boundary_edge: { from: 'first', to: 'handler', kind: 'reads', file_path: 'main.go', line: 13 } }
    render(<FlowDiagnostics queries={[{ profile: 'call', gap_evidence: [gap, { ...gap, id: 'two', boundary_edge: { ...gap.boundary_edge, from: 'second' } }], truncation: { truncated: false }, coverage_limited: false }]}  />)
    fireEvent.click(screen.getByRole('button', { name: /Warnings and diagnostics/ }))
    expect(screen.getByRole('dialog').querySelectorAll('code')).toHaveLength(2)
    expect(screen.queryByText(/2 contexts/)).toBeNull()
  })

  it('keeps unexplained incompleteness accessible through the warning dialog', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', coverage_limited: true, truncation: { truncated: false } }]}  />)
    fireEvent.click(screen.getByRole('button', { name: 'Warnings and diagnostics (1 categories)' }))
    expect(screen.getByRole('dialog').textContent).toContain('does not mean the search is still running')
  })

  it('does not hide an unlocated gap when the same category also contains excluded accesses', () => {
    const gap = { id: 'access', nature: 'normal_filter', code: 'access_value_flow_unproven', scope: 'root' as const, boundary_edge: { from: 'field', to: 'handler', kind: 'reads', file_path: 'exec.go', line: 34 } }
    render(<FlowDiagnostics queries={[{ profile: 'call', gaps: [gap.code], gap_evidence: [gap, { id: 'unknown', code: gap.code }], truncation: { truncated: false }, coverage_limited: false }]} pathCounts={{ verified: 1, candidate: 0 }} />)
    fireEvent.click(screen.getByRole('button', { name: 'Warnings and diagnostics (1 categories)' }))
    expect(screen.getByRole('dialog').textContent).toContain('Gaps: Access record lacks value propagation evidence')
    expect(screen.getByText('Excluded access relations (1 records)')).toBeTruthy()
  })

  it('uses backend filtering independently of the displayed path count', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', gaps: ['access_value_flow_unproven'], gap_evidence: [{
      id: 'receiver', code: 'access_value_flow_unproven', nature: 'normal_filter', scope: 'root',
      boundary_edge: { from: 'field', to: 'handler', kind: 'reads', file_path: 'exec.go', line: 34 },
    }], truncation: { truncated: false }, coverage_limited: false }]} pathCounts={{ verified: 0, candidate: 0 }} />)
    expect(screen.getByRole('button', { name: 'Diagnostics (1 filtered records)' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: /Warnings and diagnostics/ })).toBeNull()
  })

  it('keeps specific reasons and locations inside the diagnostics dialog', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', coverage_limited: true, gaps: ['value_definition_missing'], gap_evidence: [{
      id: 'missing', nature: 'evidence_missing', code: 'value_definition_missing',
      diagnostic: { code: 'value_definition_missing', file_path: 'exec.go', line: 18 },
    }], truncation: { truncated: false } }]} pathCounts={{ verified: 2, candidate: 0 }} />)
    expect(screen.getByRole('status').textContent).not.toContain('Reaching value definition unavailable')
    fireEvent.click(screen.getByRole('button', { name: 'Warnings and diagnostics (1 categories)' }))
    expect(screen.getByText('Reaching value definition unavailable · exec.go:18')).toBeTruthy()
    expect(screen.queryByText('Gaps: Reaching value definition unavailable')).toBeNull()
  })

  it.each(['empty', 'unlocated', 'persisted', 'truncated'] as const)('retains %s access evidence as a warning', (scenario) => {
    const gap = { id: 'access', code: 'access_value_flow_unproven', scope: 'root' as const,
      boundary_edge: scenario === 'unlocated' ? undefined : { from: 'field', to: 'handler', kind: 'reads', file_path: 'exec.go', line: 34 },
      diagnostic: scenario === 'persisted' ? { code: 'access_value_flow_unproven', node_id: 'operation' } : undefined,
      truncated: scenario === 'truncated' }
    render(<FlowDiagnostics queries={[{ profile: 'call', gaps: [gap.code], gap_evidence: [gap], truncation: { truncated: false }, coverage_limited: false }]} pathCounts={{ verified: scenario === 'empty' ? 0 : 1, candidate: 0 }} />)
    fireEvent.click(screen.getByRole('button', { name: 'Warnings and diagnostics (1 categories)' }))
    expect(screen.queryByText(/Excluded access relations/)).toBeNull()
    expect(screen.getByRole('dialog').textContent).toContain('Access record lacks value propagation evidence')
  })

  it('renders candidate discovery once without an empty separator', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', gaps: ['candidate_discovery_incomplete', 'candidate_discovery_incomplete'], gap_evidence: [{ id: 'candidate_discovery_incomplete', code: 'candidate_discovery_incomplete' }], truncation: { truncated: false }, coverage_limited: false }]}  />)
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(screen.queryByText('Gaps: Candidate discovery incomplete')).toBeNull()
    const button = screen.getByRole('button', { name: /Warnings and diagnostics/ })
    fireEvent.click(button)
    expect(screen.getByRole('dialog').textContent).toContain('Gaps: Candidate discovery incomplete')
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(document.activeElement).toBe(button)
  })

  it('groups repeated upgrade outcomes and retains candidate details', () => {
    const statuses = ['a.go', 'b.go'].map((file) => ({ candidate_key: `${file}\u0000handler\u0000`, state: 'upgraded', gap_codes: ['caller_missing', 'candidate_scope_unresolved'] }))
    const { container } = render(<FlowDiagnostics queries={[{ profile: 'call', upgrade_statuses: [...statuses, statuses[0]], truncation: { truncated: false }, coverage_limited: false }]}  />)
    fireEvent.click(screen.getByRole('button', { name: /Warnings and diagnostics/ }))
    expect(container.querySelector('summary')?.textContent).toBe('Full-value upgrade: Enriched facts published [Caller context missing, Candidate scope unresolved] ×2')
    expect(screen.getByText(/^a.go · handler:/)).toBeTruthy()
    expect(screen.getByText(/^b.go · handler:/)).toBeTruthy()
  })

  it('renders persisted value analysis losses explicitly', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', gaps: ['value_binding_budget', 'value_definition_missing'], truncation: { truncated: false }, coverage_limited: false }]}  />)
    fireEvent.click(screen.getByRole('button', { name: /Warnings and diagnostics/ }))
    expect(screen.getByText(/Value binding budget exhausted/)).toBeTruthy()
    expect(screen.getByText(/Reaching value definition unavailable/)).toBeTruthy()
  })

  it('edits depth in one numeric field and clamps completed values', () => {
    const onChange = vi.fn()
    render(<FlowDepthControl value={8} onChange={onChange} />)

    const input = screen.getByRole('spinbutton', { name: 'Depth' }) as HTMLInputElement
    expect(input.value).toBe('8')
    expect(screen.queryByRole('combobox', { name: 'Depth' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Presets' })).toBeNull()
    fireEvent.change(input, { target: { value: '18' } })
    expect(onChange).not.toHaveBeenCalled()
    fireEvent.blur(input)
    expect(onChange).toHaveBeenCalledWith(18)
    fireEvent.change(input, { target: { value: '501' } })
    fireEvent.blur(input)
    expect(onChange).toHaveBeenCalledWith(500)
    expect(input.value).toBe('500')
    input.focus()
    fireEvent.change(input, { target: { value: '0' } })
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onChange).toHaveBeenCalledWith(1)
  })

  it('restores an empty depth without changing the active value', () => {
    const onChange = vi.fn()
    const { rerender } = render(<FlowDepthControl value={11} onChange={onChange} />)

    const input = screen.getByRole('spinbutton', { name: 'Depth' }) as HTMLInputElement
    fireEvent.change(input, { target: { value: '' } })
    expect(input.value).toBe('')
    fireEvent.blur(input)
    expect(input.value).toBe('11')
    expect(onChange).not.toHaveBeenCalled()
    rerender(<FlowDepthControl value={24} onChange={onChange} />)
    expect(input.value).toBe('24')
  })


  it('emits a selected node from a rendered call path', () => {
    const onSelect = vi.fn()
    const path: FlowPath = { nodes: [node, sink], edges: [{ from: 'n1', to: 'n2', kind: 'calls' }], direction: 'forward' }
    render(<FlowPathList title="Call paths" paths={[path]} onSelect={onSelect} />)

    fireEvent.click(screen.getByTitle('View os.exec source'))
    expect(onSelect).toHaveBeenCalledWith(sink)
  })

  it('windows large path result sets and updates the rendered slice on scroll', () => {
    const paths = Array.from({ length: 100 }, (_, index): FlowPath => ({
      nodes: [{ ...node, id: `n-${index}`, name: `handler-${index}`, qual_name: `api.handler-${index}` }],
      edges: [],
      direction: 'forward',
    }))
    const { container } = render(<FlowPathList title="Call paths" paths={paths} onSelect={() => undefined} />)

    expect(screen.queryByText('api.handler-99')).toBeNull()
    expect(screen.getAllByRole('article').length).toBeLessThan(20)
    const viewport = container.querySelector('.flow-path-viewport') as HTMLDivElement
    fireEvent.scroll(viewport, { target: { scrollTop: 99 * 170 } })
    expect(screen.getByText('api.handler-99')).toBeTruthy()
  })

  it('renders and clears multi-node selections inside the search field', () => {
    const onChange = vi.fn()
    const { container } = render(<MultiNodePicker label="Endpoints" values={[node, sink]} onChange={onChange} />)

    expect(screen.getByLabelText('2 records')).toBeTruthy()
    expect(container.querySelector('.multi-node-input')?.classList.contains('has-selection')).toBe(true)
    expect(screen.getByTitle('api.handler')).toBeTruthy()
    expect(screen.getByTitle('os.exec')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Clear all' }))
    expect(onChange).toHaveBeenCalledWith([])
  })

  it('lets selected flow endpoints consume the unused input width', () => {
    const { container } = render(<FlowEndpointPicker label="Endpoints" role="source" codeMode={false} values={[node, sink]} onChange={() => undefined} />)

    const field = container.querySelector('.multi-node-input')
    expect(field?.classList.contains('has-selection')).toBe(true)
    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'more' } })
    expect(field?.classList.contains('has-query')).toBe(true)
  })

  it.each([
    ['call tree', (onChange: (nodes: GraphNode[]) => void) => <MultiNodePicker label="Endpoints" values={[]} onChange={onChange} />, [node, sink]],
    ['flow search', (onChange: (nodes: GraphNode[]) => void) => <FlowEndpointPicker label="Endpoints" role="source" codeMode={false} values={[]} onChange={onChange} />, [sink, node]],
  ])('confirms multiple %s candidates together', async (_name, picker, expected) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify([node, sink]), { status: 200 })))
    const onChange = vi.fn()
    render(picker(onChange))

    const input = screen.getByRole('combobox')
    input.focus()
    fireEvent.change(input, { target: { value: 'api' } })
    const initialOptions = await screen.findAllByRole('option')
    const list = screen.getByRole('listbox')
    expect(list.classList.contains('candidate-popover-list')).toBe(true)
    expect(list.parentElement?.querySelector(':scope > .node-results-actions')).toBeTruthy()
    expect(list.contains(screen.getByRole('button', { name: 'OK' }))).toBe(false)
    fireEvent.mouseDown(initialOptions[0])
    fireEvent.click(initialOptions[0])
    expect(document.activeElement).toBe(input)
    expect(initialOptions[0].getAttribute('aria-selected')).toBe('true')
    fireEvent.click(initialOptions[1])
    expect(onChange).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'OK' }))

    expect(onChange).toHaveBeenCalledWith(expected)
  })

  it.each([
    ['sink callers/callees', <MultiNodePicker label="Endpoints" values={[]} onChange={() => undefined} />, []],
    ['flow node mode', <FlowEndpointPicker label="Endpoints" role="source" codeMode={false} values={[]} onChange={() => undefined} />, []],
    ['flow CODE mode', <FlowEndpointPicker label="Endpoints" role="source" codeMode values={[]} onChange={() => undefined} />, { occurrences: [], truncated: false }],
  ])('shows a compact empty-candidate popover for %s', async (_name, picker, response) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify(response), { status: 200 })))
    render(picker)

    const input = screen.getByRole('combobox')
    fireEvent.change(input, { target: { value: 'missing' } })
    expect(await screen.findByRole('status')).toHaveProperty('textContent', 'No matching node candidates')
    expect(input.getAttribute('aria-expanded')).toBe('true')
    expect(screen.queryByRole('button', { name: 'OK' })).toBeNull()
    fireEvent.change(input, { target: { value: 'another' } })
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('sorts code candidates by recommendation, relation, kind, and location', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      occurrences: [{
        pattern_id: 'source:0', role: 'source', location: { file_path: 'main.go', start_line: 3 }, status: 'matched',
        candidates: [
          { node: { ...node, id: 'enclosing', file_path: 'z.go' }, relation: 'enclosing', queryable: true, recommended: false, reason: 'enclosing_callable' },
          { node: { ...sink, id: 'exact', file_path: 'a.go' }, relation: 'exact', queryable: true, recommended: true, reason: 'exact' },
        ],
      }],
      truncated: false,
    }), { status: 200 })))
    render(<FlowEndpointPicker label="Endpoints" role="source" codeMode values={[]} onChange={() => undefined} />)

    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'main' } })
    const options = await screen.findAllByRole('option')
    expect(screen.getByRole('listbox').contains(screen.getByRole('button', { name: 'OK' }))).toBe(false)
    expect(options[0].textContent).toContain('os.exec')
    expect(options[1].textContent).toContain('api.handler')
  })

  it('omits code-anchor occurrences without queryable graph nodes', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      occurrences: [{
        pattern_id: 'source:0', role: 'source', location: { file_path: 'main.go', start_line: 3 }, status: 'code_only',
        candidates: [{ node: { ...node, id: 'file', kind: 'file' }, relation: 'container', queryable: false, recommended: false, reason: 'code_only' }],
      }],
      truncated: false,
    }), { status: 200 })))
    render(<FlowEndpointPicker label="Endpoints" role="source" codeMode values={[]} onChange={() => undefined} />)

    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'main' } })
    expect(await screen.findByRole('status')).toHaveProperty('textContent', 'No matching node candidates')
    expect(screen.queryByRole('option')).toBeNull()
    expect(screen.queryByText('Only code evidence; no queryable node')).toBeNull()
  })

  it('renders readable truncation and no-path diagnostics', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', gaps: ['no_path'], truncation: { truncated: true, reasons: ["path_budget"] }, coverage_limited: false }]}  />)
    fireEvent.click(screen.getByRole('button', { name: /Warnings and diagnostics/ }))

    expect(screen.getByText(/path budget exhausted/i)).toBeTruthy()
    expect(screen.getByText(/No path/)).toBeTruthy()
  })

  it('renders the scope and triggering edge of a gap', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', gap_evidence: [{ id: 'gap-1', code: 'access_value_flow_unproven', scope: 'root', boundary_edge: { from: 'a', to: 'b', kind: 'reads', file_path: 'main.go', line: 12 } }], truncation: { truncated: false }, coverage_limited: false }]}  />)
    fireEvent.click(screen.getByRole('button', { name: /Warnings and diagnostics/ }))
    expect(screen.getByText('Access record lacks value propagation evidence · main.go:12')).toBeTruthy()
    expect(screen.getByText(/query root/i)).toBeTruthy()
    expect(screen.getByText(/main.go:12/i)).toBeTruthy()
  })

  it('shows confidence for every path and edge, including unknown values', () => {
    const path: FlowPath = { nodes: [node, sink], edges: [{ from: 'n1', to: 'n2', kind: 'calls' }], direction: 'forward', confidence: 0.8, state: 'potential' }
    render(<FlowPathList title="Call paths" paths={[path]} onSelect={() => undefined} />)

    expect(screen.getByText('80%')).toBeTruthy()
    expect(screen.getByText('Calls ·', { exact: false }).textContent).toContain('unknown')
  })

  it('renders merged entry evidence without changing the main path', () => {
    const path: FlowPath = {
      nodes: [node, sink], edges: [{ from: 'n1', to: 'n2', kind: 'calls' }], direction: 'forward',
      entry_evidence: [{ node_id: 'event', kind: 'event', name: '/users', file_path: 'main.go', line: 8 }],
    }
    render(<FlowPathList title="Call paths" paths={[path]} onSelect={() => undefined} />)

    expect(screen.getByText('Merged entry evidence (1)')).toBeTruthy()
    expect(screen.getByText(/\/users.*main.go:8/)).toBeTruthy()
  })

  it('copies a localized concise path description', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', Object.assign(Object.create(navigator), { clipboard: { writeText } }))
    const unknownSink = { ...sink, file_path: '', start_line: 0 }
    const externalSink = { ...sink, id: 'n3', qual_name: 'os.system', file_path: '', start_line: 0, external: true }
    const path: FlowPath = { nodes: [node, unknownSink, externalSink], edges: [{ from: 'n1', to: 'n2', kind: 'calls' }, { from: 'n2', to: 'n3', kind: 'calls' }], direction: 'forward', confidence: 1 }
    render(<FlowPathList title="Call paths" flowType="Call Flow" paths={[path]} onSelect={() => undefined} />)

    fireEvent.click(screen.getAllByRole('button', { name: 'Copy path' })[0])

    await waitFor(() => expect(writeText).toHaveBeenCalledWith('Call Flow · Confidence 100% Function:main.go:10:api.handler -> Calls -> Method:Location unknown:os.exec -> Calls -> Method:External dependency:os.system'))
    expect(screen.getByRole('button', { name: 'Copied' })).toBeTruthy()
  })

  it('copies every path in a group as one edge-labelled line', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', Object.assign(Object.create(navigator), { clipboard: { writeText } }))
    const paths: FlowPath[] = [
      { nodes: [node, sink], edges: [{ from: 'n1', to: 'n2', kind: 'calls' }], direction: 'forward', confidence: 1 },
      { nodes: [sink, node], edges: [{ from: 'n2', to: 'n1', kind: 'arg_of' }], direction: 'backward', confidence: 0.7 },
    ]
    render(<FlowPathList title="Call paths" flowType="Call Flow" paths={paths} onSelect={() => undefined} />)

    fireEvent.click(screen.getByRole('button', { name: 'Copy paths' }))

    await waitFor(() => expect(writeText).toHaveBeenCalledWith('Call Flow · Confidence 100% Function:main.go:10:api.handler -> Calls -> Method:exec.go:20:os.exec\nCall Flow · Confidence 70% Method:exec.go:20:os.exec -> Argument of -> Function:main.go:10:api.handler'))
    expect(screen.getByRole('button', { name: 'Copied' })).toBeTruthy()
  })

  it('renders path classification counts separately from gaps', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', truncation: { truncated: false }, coverage_limited: false }]} pathCounts={{ verified: 1, candidate: 2 }} />)

    expect(screen.getByRole('status').textContent).toBe('Data propagation (shown paths): 1 verified, 2 candidate')
  })

  it('separates call resolution counts from propagation proof', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', truncation: { truncated: false }, coverage_limited: false }]} callPathCounts={{ resolved: 1, candidate: 2, unresolved: 3, unknown: 0 }} pathCounts={{ verified: 4, candidate: 5 }} />)
    expect(screen.getByRole('status').textContent).toBe('Calls (shown paths): 1 with resolved targets, 2 with candidate calls, 3 with unresolved callsData propagation (shown paths): 4 verified, 5 candidate')
  })

  it('shows unknown call status separately from unresolved calls', () => {
    render(<FlowDiagnostics queries={[{ profile: 'call', truncation: { truncated: false }, coverage_limited: false }]} callPathCounts={{ resolved: 2, candidate: 0, unresolved: 0, unknown: 1 }} />)
    expect(screen.getByRole('status').textContent).toBe('Calls (shown paths): 2 with resolved targets, 0 with candidate calls, 0 with unresolved calls, 1 with unknown status')
  })

  it('keeps candidate call resolution without a value-flow classification badge', () => {
    const path: FlowPath = { nodes: [node, sink], edges: [], direction: 'forward', state: 'potential', classification: 'execution_only' }
    render(<FlowPathList title="Call paths" evidenceKind="call" paths={[path]} onSelect={() => undefined} />)
    expect(screen.getByText('Candidate')).toBeTruthy()
    expect(screen.queryByText('Execution only')).toBeNull()
  })

  it.each([
    ['call', false, 'No call paths found within the current index and query filters'],
    ['call', true, 'Call-flow search unfinished; no call paths found'],
    ['data', false, 'No data propagation paths found within the current index and query filters'],
    ['data', true, 'Data-flow search unfinished; no propagation paths found'],
  ] as const)('explains empty %s results with incomplete=%s', (evidenceKind, incomplete, message) => {
    render(<FlowPathList title="Paths" evidenceKind={evidenceKind} searchIncomplete={incomplete} paths={[]} onSelect={() => undefined} />)
    expect(screen.getByText(message)).toBeTruthy()
  })

  it('renders flow classification and binding slots', () => {
    const path: FlowPath = {
      nodes: [node, sink], direction: 'forward', classification: 'verified',
      edges: [{ from: 'n1', to: 'n2', kind: 'arg_of', arg_index: 2, has_arg_index: true }],
    }
    render(<FlowPathList title="Data paths" paths={[path]} onSelect={() => undefined} />)

    expect(screen.getByText('Verified')).toBeTruthy()
    expect(screen.getByText(/argument slot 2/)).toBeTruthy()
  })

  it('keeps found data paths without adding a generic completeness banner', () => {
    const path: FlowPath = { nodes: [node, sink], edges: [], direction: 'forward', confidence: 0.9, classification: 'verified' }
    render(<FlowPathList title="Data paths" searchIncomplete paths={[path]} onSelect={() => undefined} />)
    expect(screen.queryByRole('status')).toBeNull()
    expect(screen.getByText('90%')).toBeTruthy()
    expect(screen.getByText('Verified')).toBeTruthy()
    expect(screen.getByTitle('View api.handler source')).toBeTruthy()
  })

  it('loads source code and renders data-flow relations for a clicked node', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            node,
            callers: [],
            callees: [sink],
            dataflow: [{ from: 'n1', to: 'n2', kind: 'arg_of', source_file: 'main.go', line: 12, confidence: 0.7, resolution_state: 'potential' }],
            code: 'func handler() {}',
          }),
          { status: 200 },
        ),
      ),
    )
    render(<SourceCodePanel node={node} />)

    expect(await screen.findByText('func handler() {}')).toBeTruthy()
    await waitFor(() => expect(screen.getByText('api.handler → os.exec')).toBeTruthy())
    expect(screen.getByText(/Argument of/)).toBeTruthy()
    expect(screen.getByText('70%')).toBeTruthy()
    expect(screen.getByText('Candidate')).toBeTruthy()
  })

  it('renders relation metadata for callers and callees', () => {
    render(<Related title="Callers" values={[sink]} direction="caller" edges={[{ from: 'n2', to: 'n1', kind: 'returns_to', file_path: 'parent.go', line: 10, confidence: 0.7, state: 'resolved' }]} />)

    expect(screen.getByText('Returns to', { exact: false })).toBeTruthy()
    expect(screen.getByText('70%')).toBeTruthy()
    expect(screen.getByText('Resolved')).toBeTruthy()
    expect(screen.getByText(/parent\.go:10/)).toBeTruthy()
  })
})
