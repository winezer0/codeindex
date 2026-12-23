// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { CallTreeSearchPanel } from './call_tree_search_panel'
import { FlowSearchPage } from './flow_search_page'
import { CallFlowPage } from './call_flow_page'
import type { GraphNode, SymbolDetail } from '../features/graph/types'

const mocks = vi.hoisted(() => ({
  loadCallTree: vi.fn(),
  loadGraphFilterCatalog: vi.fn(),
  loadSymbol: vi.fn(),
  isSecurityRuleEndpoint: vi.fn(),
  loadSource: vi.fn(),
  resolveFlowAnchors: vi.fn(),
  searchFlow: vi.fn(),
  searchNodes: vi.fn(),
  searchSinks: vi.fn(),
  searchSources: vi.fn(),
}))

vi.mock('../api', () => mocks)
mocks.loadSource.mockResolvedValue({ path: 'source.js', target_line: 1, start_line: 1, end_line: 1, lines: [{ number: 1, text: 'source', target: true }] })
mocks.loadGraphFilterCatalog.mockResolvedValue({ node_kinds: ['function', 'method', 'closure', 'contract'], edge_kinds: ['calls'] })

const api: GraphNode = { id: 'api', name: 'route', qual_name: 'GET /users', kind: 'route', file_path: 'routes.js', start_line: 3, language: 'javascript' }
const sink: GraphNode = { id: 'sink', name: 'exec', qual_name: 'db.exec', kind: 'function', file_path: 'db.js', start_line: 20, language: 'javascript' }
const detail = (node: GraphNode): SymbolDetail => ({ node, code: `function ${node.name}() {}`, callers: [], callees: [], dataflow: [] })

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
  window.localStorage.clear()
  mocks.loadSource.mockResolvedValue({ path: 'source.js', target_line: 1, start_line: 1, end_line: 1, lines: [{ number: 1, text: 'source', target: true }] })
  history.replaceState({}, '', '/')
})

async function selectNode(placeholder: string, query: string, node: GraphNode) {
  await waitFor(() => expect(mocks.loadGraphFilterCatalog).toHaveBeenCalled())
  const input = screen.getByPlaceholderText(placeholder)
  input.focus()
  fireEvent.change(input, { target: { value: query } })
  await waitFor(() => expect(mocks.searchNodes).toHaveBeenCalled(), { timeout: 1000 })
  fireEvent.click(await screen.findByText(node.qual_name || node.name))
  fireEvent.click(screen.getByRole('button', { name: 'OK' }))
}

describe('Flow Search page', () => {
  it('explains actual missing evidence alongside found propagation paths', async () => {
    mocks.searchNodes.mockResolvedValue([api])
    mocks.searchFlow.mockResolvedValue({
      paths: [], data_paths: [{ nodes: [api, sink], edges: [], direction: 'forward', confidence: 0.9, classification: 'verified' }],
      diagnostics: [{ profile: 'taint', truncation: { truncated: false }, coverage_limited: true, gaps: ['value_definition_missing'], gap_evidence: [{
        id: 'missing', nature: 'evidence_missing', code: 'value_definition_missing',
        diagnostic: { code: 'value_definition_missing', file_path: 'routes.js', line: 3 },
      }] }],
    })
    render(<FlowSearchPage ready />)
    await selectNode('API / source / caller', 'rou', api)
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
    const diagnostics = await screen.findByRole('button', { name: /Warnings and diagnostics/ })
    expect(screen.queryByText(/Data-flow query limitations/)).toBeNull()
    expect(screen.getByText('90%')).toBeTruthy()
    expect(screen.getByText('Verified', { selector: '.badge' })).toBeTruthy()
    fireEvent.click(diagnostics)
    expect(screen.getByRole('dialog').textContent).toContain('routes.js:3')
  })

  it('closes old diagnostics when another query starts and keeps new diagnostics closed', async () => {
    mocks.searchNodes.mockResolvedValue([api])
    const result = { paths: [], data_paths: [], diagnostics: [{ profile: 'taint', truncation: { truncated: false }, coverage_limited: true, gaps: ['callsite_missing'] }] }
    mocks.searchFlow.mockResolvedValue(result)
    render(<FlowSearchPage ready />)
    await selectNode('API / source / caller', 'rou', api)
    const search = screen.getByRole('button', { name: 'Start search' })
    fireEvent.click(search)
    fireEvent.click(await screen.findByRole('button', { name: /Warnings and diagnostics/ }))
    expect(screen.getByRole('dialog')).toBeTruthy()
    let finish!: (value: typeof result) => void
    mocks.searchFlow.mockImplementationOnce(() => new Promise((resolve) => { finish = resolve }))
    fireEvent.click(search)
    expect(screen.queryByRole('dialog')).toBeNull()
    finish(result)
    await screen.findByRole('button', { name: /Warnings and diagnostics/ })
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('keeps empty data results without falling back to call results', async () => {
    mocks.searchNodes.mockResolvedValue([api])
    mocks.searchFlow.mockResolvedValue({
      include_call_flow: false, include_data_flow: true, paths: [], data_paths: [], diagnostics: [{ profile: 'taint', truncation: { truncated: false }, coverage_limited: true }],
    })
    render(<FlowSearchPage ready />)
    await selectNode('API / source / caller', 'rou', api)
    fireEvent.click(screen.getByRole('checkbox', { name: 'Include call flow' }))
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
    expect(await screen.findByText('No propagation paths found; analysis coverage is limited')).toBeTruthy()
    expect(screen.queryByText('Call paths')).toBeNull()
    expect(mocks.searchFlow).toHaveBeenCalledTimes(1)
    expect(mocks.searchFlow.mock.calls[0][0].include_call_flow).toBe(false)
    expect(screen.queryByText('Execution only')).toBeNull()
  })

  it('disables search until an endpoint is selected', async () => {
    mocks.searchNodes.mockResolvedValue([api])
    render(<FlowSearchPage ready />)
    const search = screen.getByRole('button', { name: 'Start search' }) as HTMLButtonElement
    expect(search.disabled).toBe(true)
    fireEvent.click(search)
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(mocks.searchFlow).not.toHaveBeenCalled()
    await selectNode('API / source / caller', 'rou', api)
    expect(search.disabled).toBe(false)
  })

  it('reopens the missing-flow-mode warning on every search attempt', async () => {
    mocks.searchNodes.mockResolvedValue([api])
    render(<FlowSearchPage ready />)
    await selectNode('API / source / caller', 'rou', api)
    fireEvent.click(screen.getByRole('checkbox', { name: 'Include call flow' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'Include data flow' }))
    const search = screen.getByRole('button', { name: 'Start search' })

    for (let attempt = 0; attempt < 2; attempt += 1) {
      fireEvent.click(search)
      expect(screen.getByRole('alertdialog').textContent).toContain('Select call flow or data flow first.')
      fireEvent.click(screen.getByRole('button', { name: 'OK' }))
      expect(screen.queryByRole('alertdialog')).toBeNull()
    }
    expect(mocks.searchFlow).not.toHaveBeenCalled()
  })



  it('searches an API-to-sink path and opens source for a clicked hop', async () => {
    mocks.searchNodes.mockImplementation((query: string) => Promise.resolve(query === 'rou' ? [api] : [sink]))
    mocks.searchFlow.mockResolvedValue({ paths: [{ nodes: [api, sink], edges: [{ from: api.id, to: sink.id, kind: 'calls' }], direction: 'forward' }], truncation: { truncated: false } })
    mocks.loadSymbol.mockImplementation((id: string) => Promise.resolve(detail(id === api.id ? api : sink)))
    render(<FlowSearchPage ready />)

    await selectNode('API / source / caller', 'rou', api)
    await selectNode('Sink / callee (optional)', 'exe', sink)
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))

    await waitFor(() => expect(mocks.searchFlow).toHaveBeenCalledWith(expect.objectContaining({ from_ids: [api.id], to_ids: [sink.id] }), expect.any(AbortSignal), ''))
    fireEvent.click(await screen.findByTitle('View db.exec source'))
    expect(await screen.findByText('function exec() {}')).toBeTruthy()
  })

  it('sends only data-flow evidence classifications while keeping call flow enabled', async () => {
    mocks.searchNodes.mockResolvedValue([api])
    mocks.searchFlow.mockResolvedValue({ paths: [], data_paths: [], truncation: { truncated: false } })
    render(<FlowSearchPage ready />)

    fireEvent.click(screen.getByText('Data-flow evidence (0)'))
    expect(screen.queryByRole('checkbox', { name: 'Execution only' })).toBeNull()
    fireEvent.click(screen.getByRole('checkbox', { name: 'Verified' }))
    await selectNode('API / source / caller', 'rou', api)
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))

    await waitFor(() => expect(mocks.searchFlow).toHaveBeenCalledWith(expect.objectContaining({ include_call_flow: true, include_data_flow: true, data_classifications: ['verified'] }), expect.any(AbortSignal), ''))
  })

  it('uses the same endpoint input to select a CODE anchor node before flow search', async () => {
    mocks.resolveFlowAnchors.mockResolvedValue({
      occurrences: [{
        pattern_id: 'source:0',
        role: 'source',
        location: { file_path: 'routes.js', start_line: 3, role: 'source' },
        code: 'router.get("/users", route)',
        status: 'matched',
        candidates: [{ node: api, relation: 'exact', queryable: true, recommended: true, reason: 'contract_at_match' }],
      }],
      truncation: { truncated: false },
    })
    mocks.searchFlow.mockResolvedValue({ paths: [], truncation: { truncated: false } })
    render(<FlowSearchPage ready />)

    await waitFor(() => expect(mocks.loadGraphFilterCatalog).toHaveBeenCalled())
    fireEvent.click(screen.getByRole('checkbox', { name: 'CODE mode' }))
    const sourceInput = screen.getByPlaceholderText('API / source / caller')
    sourceInput.focus()
    fireEvent.change(sourceInput, { target: { value: 'handler\\(' } })
    await waitFor(() => expect(mocks.resolveFlowAnchors).toHaveBeenCalledWith(expect.objectContaining({ source_patterns: ['handler\\('], node_kinds: expect.arrayContaining(['contract']) }), expect.any(AbortSignal), ''))
    fireEvent.click(await screen.findByText(api.qual_name || api.name))
    fireEvent.click(screen.getByRole('button', { name: 'OK' }))
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))

    await waitFor(() => expect(mocks.searchFlow).toHaveBeenCalledWith(expect.objectContaining({ from_ids: [api.id], to_ids: [], include_call_flow: true, include_data_flow: true }), expect.any(AbortSignal), ''))
  })
})

describe('Call tree pages', () => {
  it.each(['callers', 'flowsearch'] as const)('keeps pending %s requests on tab switches and aborts them on scope changes', async (tab) => {
    history.replaceState({}, '', `?flow_tab=${tab}&flow_caller_root_id=sink&flow_from_id=api`)
    mocks.loadSymbol.mockImplementation((id: string) => Promise.resolve(detail(id === sink.id ? sink : api)))
    let requestSignal: AbortSignal | undefined
    let finishRequest: (() => void) | undefined
    const response = { roots: [sink], paths: [{ nodes: [sink, api], edges: [], direction: 'callers' }], truncation: { truncated: false } }
    if (tab === 'callers') {
      mocks.loadCallTree.mockImplementation((_direction, _roots, _depth, _limit, signal: AbortSignal) => {
        requestSignal = signal
        return new Promise((resolve) => { finishRequest = () => resolve(response) })
      })
    } else {
      mocks.searchFlow.mockImplementation((_request, signal: AbortSignal) => {
        requestSignal = signal
        return new Promise((resolve) => { finishRequest = () => resolve(response) })
      })
    }
    const { rerender } = render(<CallFlowPage ready contextKey="project-a" />)
    await waitFor(() => expect((screen.getByRole('button', { name: 'Start search' }) as HTMLButtonElement).disabled).toBe(false))
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
    await waitFor(() => expect(requestSignal).toBeDefined())
    fireEvent.click(screen.getByRole('tab', { name: 'Callee Query' }))
    expect(requestSignal?.aborted).toBe(false)
    finishRequest!()
    await waitFor(() => expect(screen.getAllByTitle('View GET /users source')).toHaveLength(1))
    fireEvent.click(screen.getByRole('tab', { name: tab === 'callers' ? 'Caller Query' : 'Flow Search' }))
    expect(screen.getByRole('tabpanel').querySelector('[title="View GET /users source"]')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
    await waitFor(() => expect(requestSignal?.aborted).toBe(false))
    rerender(<CallFlowPage ready contextKey="project-a" packageFilter="new-package" />)
    expect(requestSignal?.aborted).toBe(true)
    expect(screen.queryAllByTitle('View GET /users source')).toHaveLength(0)
    finishRequest!()
    await waitFor(() => expect((screen.getByRole('button', { name: 'Start search' }) as HTMLButtonElement).disabled).toBe(false))
    expect(screen.queryAllByTitle('View GET /users source')).toHaveLength(0)
  })

  it('keeps all three query results across tab switches and clears them when the scope changes', async () => {
    history.replaceState({}, '', '?flow_caller_root_id=sink&flow_callee_root_id=sink&flow_from_id=api')
    mocks.loadSymbol.mockImplementation((id: string) => Promise.resolve(detail(id === sink.id ? sink : api)))
    mocks.loadCallTree.mockImplementation((direction: string) => Promise.resolve({ roots: [sink], paths: [{ nodes: [sink, api], edges: [], direction }], truncation: { truncated: false } }))
    mocks.searchFlow.mockResolvedValue({ paths: [{ nodes: [api, sink], edges: [], direction: 'forward' }], truncation: { truncated: false } })
    const { rerender } = render(<CallFlowPage ready contextKey="project-a" />)

    await screen.findByText('GET /users')
    expect(mocks.searchFlow).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
    await screen.findByTitle('View db.exec source')
    const flowPanel = screen.getByRole('tabpanel')

    for (const name of ['Caller Query', 'Callee Query']) {
      fireEvent.click(screen.getByRole('tab', { name }))
      await waitFor(() => expect((screen.getByRole('tabpanel').querySelector('.flow-search-button') as HTMLButtonElement).disabled).toBe(false))
      fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
      await waitFor(() => expect(screen.getByRole('tabpanel').querySelector('[title="View GET /users source"]')).toBeTruthy())
    }
    expect(mocks.loadCallTree).toHaveBeenCalledTimes(2)
    fireEvent.click(screen.getByRole('tab', { name: 'Flow Search' }))
    expect(screen.getByRole('tabpanel')).toBe(flowPanel)
    expect(screen.getByRole('tabpanel').querySelector('[title="View db.exec source"]')).toBeTruthy()
    expect(mocks.searchFlow).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('tab', { name: 'Caller Query' }))
    expect(screen.getByRole('tabpanel').querySelector('[title="View GET /users source"]')).toBeTruthy()
    expect(mocks.loadCallTree).toHaveBeenCalledTimes(2)

    rerender(<CallFlowPage ready contextKey="project-b" packageFilter="new-package" />)
    expect(screen.queryAllByTitle('View GET /users source')).toHaveLength(0)
    expect(screen.queryAllByTitle('View db.exec source')).toHaveLength(0)
    await waitFor(() => expect((screen.getByRole('tabpanel').querySelector('.flow-search-button') as HTMLButtonElement).disabled).toBe(false))
    expect(mocks.loadCallTree).toHaveBeenCalledTimes(2)
    expect(mocks.searchFlow).toHaveBeenCalledTimes(1)
  })

  it.each([
    ['callers', false], ['callees', false],
    ['callers', true], ['callees', true],
  ] as const)('refreshes unchanged %s searches after URL restoration=%s', async (direction, restore) => {
    mocks.searchNodes.mockResolvedValue([sink])
    mocks.loadSymbol.mockResolvedValue(detail(sink))
    mocks.loadCallTree.mockResolvedValue({ roots: [sink], paths: [{ nodes: [sink, api], edges: [], direction }], truncation: { truncated: false } })
    if (restore) history.replaceState({}, '', `?flow_${direction === 'callers' ? 'caller' : 'callee'}_root_id=sink`)
    render(<CallTreeSearchPanel title={direction} ready direction={direction} />)

    if (!restore) {
      await selectNode('Search a sink or function', 'exe', sink)
    } else {
      await screen.findByText('db.exec')
    }
    expect(mocks.loadCallTree).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
    await screen.findByTitle('View GET /users source')
    const initialRequest = mocks.loadCallTree.mock.calls[0]
    for (let attempt = 2; attempt <= 3; attempt += 1) {
      fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
      await waitFor(() => expect(mocks.loadCallTree).toHaveBeenCalledTimes(attempt))
      expect(mocks.loadCallTree.mock.calls[attempt - 1]).toEqual([
        ...initialRequest.slice(0, 4), expect.any(AbortSignal), ...initialRequest.slice(5),
      ])
      expect(await screen.findByTitle('View GET /users source')).toBeTruthy()
    }
  })

  it.each(['callers', 'callees'] as const)('loads %s paths and opens source', async (direction) => {
    mocks.searchNodes.mockResolvedValue([sink])
    mocks.loadCallTree.mockResolvedValue({ roots: [sink], paths: [{ nodes: [sink, api], edges: [{ from: sink.id, to: api.id, kind: 'calls' }], direction }], truncation: { truncated: false } })
    mocks.loadSymbol.mockResolvedValue(detail(api))
    render(<CallTreeSearchPanel title={direction === 'callers' ? 'Caller Query' : 'Callee Query'} ready direction={direction} />)

		fireEvent.click(screen.getAllByRole('group')[1])
		fireEvent.click(screen.getByRole('checkbox', { name: 'AST resolved' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'Candidate' }))
    await selectNode('Search a sink or function', 'exe', sink)
    expect(mocks.loadCallTree).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
    await waitFor(() => expect(mocks.loadCallTree).toHaveBeenCalledWith(direction, [sink.id], 24, 500, expect.any(AbortSignal), { origins: ['ast_resolved'], states: ['potential'] }, '', 'confidence', 'semantic_dedup'))
    fireEvent.click(await screen.findByTitle('View GET /users source'))
    expect(await screen.findByText('function route() {}')).toBeTruthy()
  })

  it.each(['callers', 'callees'] as const)('does not render the any-node hint for %s', (direction) => {
    render(<CallTreeSearchPanel title={direction === 'callers' ? 'Caller Query' : 'Callee Query'} ready direction={direction} />)

    expect(screen.queryByText('Disable to select any graph node')).toBeNull()
    const row = screen.getByRole('button', { name: 'Start search' }).parentElement
    expect(row?.classList.contains('flow-query-row-single')).toBe(true)
    expect(row?.contains(screen.getByRole('combobox', { name: 'Search a sink or function' }))).toBe(true)
    expect(row?.contains(screen.getByRole('combobox', { name: 'Path filter:' }))).toBe(true)
    expect(row?.contains(screen.getByRole('combobox', { name: 'Result order:' }))).toBe(true)
    expect(row?.querySelectorAll('.flow-result-sort-separated')).toHaveLength(2)
    expect(screen.queryByText(/Data-flow evidence/)).toBeNull()
  })


  it('restores only the active query direction from its own URL key', async () => {
    history.replaceState({}, '', '?flow_caller_root_id=sink&flow_callee_root_id=api')
    mocks.loadSymbol.mockImplementation((id: string) => Promise.resolve(detail(id === sink.id ? sink : api)))
    mocks.loadCallTree.mockResolvedValue({ roots: [], paths: [], truncation: { truncated: false } })
    const { rerender } = render(<CallTreeSearchPanel key="callers" title="callers" ready direction="callers" />)
    await screen.findByText('db.exec')
    expect(mocks.loadCallTree).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
    await waitFor(() => expect(mocks.loadCallTree).toHaveBeenCalledWith('callers', ['sink'], expect.any(Number), 500, expect.any(AbortSignal), expect.any(Object), '', 'confidence', 'semantic_dedup'))
    rerender(<CallTreeSearchPanel key="callees" title="callees" ready direction="callees" />)
    await screen.findByText('GET /users')
    expect(mocks.loadCallTree).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: 'Start search' }))
    await waitFor(() => expect(mocks.loadCallTree).toHaveBeenCalledWith('callees', ['api'], expect.any(Number), 500, expect.any(AbortSignal), expect.any(Object), '', 'confidence', 'semantic_dedup'))
    expect(new URL(location.href).searchParams.get('flow_caller_root_id')).toBe('sink')
  })

})
