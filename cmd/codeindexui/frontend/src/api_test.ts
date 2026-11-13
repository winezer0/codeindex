import { afterEach, describe, expect, it, vi } from 'vitest'

import { browseServerPath, closeProject, loadContractRelations, loadEntrypoints, loadFiles, loadGraph, loadGraphFilterCatalog, loadHotspots, loadImportBindings, loadProjectImportBindings, loadSourceSinkGraph, loadSymbol, loadUNRS, request, setProjectScope, startProjectTask } from './api'

afterEach(() => {
  setProjectScope()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('request', () => {
  it('returns decoded JSON for a successful response', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('{"ready":true}', { status: 200 })))
    await expect(request<{ ready: boolean }>('/api/codegraph/status')).resolves.toEqual({ ready: true })
  })

  it.each([
    [JSON.stringify({ error: 'project missing' }), 'project missing'],
    ['', 'Request failed (500)'],
  ])('reports failed requests', async (body, message) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(body, { status: 500 })))
    await expect(request('/api/codegraph/status')).rejects.toThrow(message)
  })
})

describe('API contracts', () => {
  it('preserves the file catalog snapshot identity', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ snapshot_identity: 'snapshot-v1', files: [] }), { status: 200 })))
    await expect(loadFiles()).resolves.toEqual({ snapshot_identity: 'snapshot-v1', files: [], total: 0, page: 1, page_size: 25, total_pages: 1, total_size: 0, truncated: false, languages: [] })
  })
  it('starts a destructive rebuild with an explicit action', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"id":"task"}', { status: 202 }))
    vi.stubGlobal('fetch', fetchMock)
	await startProjectTask('C:/repo', 'rebuild', false, { enable_lsp: false, enable_scip: false, enable_ts_types: true, enable_go_analysis: true, enable_stdlib_callable_fallback: true })
	expect(fetchMock).toHaveBeenCalledWith('/api/codegraph/project/tasks', expect.objectContaining({ method: 'POST', body: JSON.stringify({ root: 'C:/repo', action: 'rebuild', include_test_files: false, semantic_config: { enable_lsp: false, enable_scip: false, enable_ts_types: true, enable_go_analysis: true, enable_stdlib_callable_fallback: true } }) }))
  })

  it('closes the active project connection', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"ready":false}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await closeProject()
    expect(fetchMock).toHaveBeenCalledWith('/api/codegraph/project/close', expect.objectContaining({ method: 'POST' }))
  })






  it('browses a server directory and encodes its path', async () => {
    const listing = { path: 'C:/repo with space', parent: 'C:/', entries: [] }
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify(listing), { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await expect(browseServerPath('database', listing.path)).resolves.toEqual(listing)
    expect(fetchMock).toHaveBeenCalledWith('/api/codegraph/project/browse?kind=database&path=C%3A%2Frepo+with+space', expect.objectContaining({ signal: expect.any(AbortSignal) }))
  })

  it.each(['directory', 'database', 'file'] as const)('allows 60 seconds for the %s browser request', async (kind) => {
    vi.useFakeTimers()
    let signal: AbortSignal | undefined
    vi.stubGlobal('fetch', vi.fn((_path: string, init: RequestInit) => {
      signal = init.signal as AbortSignal
      return new Promise<Response>((_resolve, reject) => {
        signal!.addEventListener('abort', () => reject(signal!.reason), { once: true })
      })
    }))
    const pending = expect(browseServerPath(kind)).rejects.toMatchObject({ name: 'AbortError' })
    await vi.advanceTimersByTimeAsync(30_000)
    expect(signal?.aborted).toBe(false)
    await vi.advanceTimersByTimeAsync(29_999)
    expect(signal?.aborted).toBe(false)
    await vi.advanceTimersByTimeAsync(1)
    expect(signal?.aborted).toBe(true)
    await pending
    expect(vi.getTimerCount()).toBe(0)
  })

  it('passes optional symbol relation and data-flow details through the canonical endpoint', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadSymbol('node/name', undefined, { depth: 4, includeDataflow: true }, '')
    expect(fetchMock).toHaveBeenCalledWith('/api/codegraph/symbol/node%2Fname?depth=4&include_dataflow=true', expect.objectContaining({ signal: expect.any(AbortSignal) }))
  })

  it('retains native local evidence and maps source locations and state for display', async () => {
    const native = {
      dataflow: [{ from: 'a', to: 'b', kind: 'arg_of', source_file: 'main.go', line: 3, source_col: 7,
        resolution_state: 'potential', confidence: 0, call_site_id: 'site', arg_index: 2, has_arg_index: true,
        meta: { proof: ['binding'] } }],
      dataflow_snapshot_identity: 'snapshot', dataflow_truncation: { truncated: true, reasons: ['max_edges'] },
      errors: ['local data-flow context is incomplete'],
    }
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify(native), { status: 200 })))
    await expect(loadSymbol('a')).resolves.toEqual({ ...native, dataflow: [
      { ...native.dataflow[0], file_path: 'main.go', state: 'potential' },
    ] })
  })




  it('encodes the complete project scope and package filter in graph requests', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    setProjectScope({ scope_id: 'scope-1', workspace_id: 'ws', repo_prefix: 'repo', project_id: '.' })
    await loadGraph(25, undefined, '', {}, 'net/http')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/graph/all?limit=25&scope_id=scope-1&workspace_id=ws&repo_prefix=repo&project_id=.&package=net%2Fhttp')
  })

  it('loads derived code entrypoints with filters', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"items":[]}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadEntrypoints(undefined, 'github.com/example', { language: 'go', includeTests: true, page: 2, pageSize: 25 })
    expect(fetchMock).toHaveBeenCalledWith('/api/codegraph/entrypoints?language=go&include_tests=true&page=2&page_size=25&package=github.com%2Fexample', expect.objectContaining({ signal: expect.any(AbortSignal) }))
  })

  it('loads project import bindings with pagination and scope filters', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"items":[]}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadProjectImportBindings({ scope_id: 'scope-1', workspace_id: 'ws', repo_prefix: 'repo', project_id: 'app' }, 'net/http', { page: 2, pageSize: 25 })
    expect(fetchMock).toHaveBeenCalledWith('/api/codegraph/imports/all?page=2&page_size=25&scope_id=scope-1&workspace_id=ws&repo_prefix=repo&project_id=app&package=net%2Fhttp', expect.objectContaining({ signal: expect.any(AbortSignal) }))
  })

  it('loads contract relations from the relations endpoint', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"relations":[]}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadContractRelations(undefined, 'net/http')
    expect(fetchMock).toHaveBeenCalledWith('/api/codegraph/contracts/relations?package=net%2Fhttp', expect.objectContaining({ signal: expect.any(AbortSignal) }))
  })

  it('preserves UNRS mode and graph query parameters', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"items":[]}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadUNRS(undefined, 'net/http', 'nodes', { query: 'missing', kind: 'module', page: 2, pageSize: 25 })
    expect(fetchMock).toHaveBeenCalledWith('/api/codegraph/unrs?mode=nodes&q=missing&kind=module&page=2&pageSize=25&package=net%2Fhttp', expect.objectContaining({ signal: expect.any(AbortSignal) }))
  })

  it('uses an explicit package filter for graph requests', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadGraph(25, undefined, '', {}, '')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/graph/all?limit=25')
  })

  it('clears a stale package filter for the graph catalog', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadGraphFilterCatalog(undefined, '')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/graph/options')
  })

  it('loads files with an explicit scope without relying on global state', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"files":[]}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadFiles({ scope_id: 'scope-2', workspace_id: 'ws', repo_prefix: 'repo|services/api', project_id: 'services/api' }, 'catalog')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/files?scope_id=scope-2&workspace_id=ws&repo_prefix=repo%7Cservices%2Fapi&project_id=services%2Fapi&package=catalog')
  })

  it('loads file imports with an explicit project scope', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('[]', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadImportBindings('src/main.ts', { scope_id: 'scope-2', workspace_id: 'ws', repo_prefix: 'repo', project_id: 'app' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/imports?file=src%2Fmain.ts&scope_id=scope-2&workspace_id=ws&repo_prefix=repo&project_id=app')
  })

  it('clears a stale global scope when files are loaded for all projects', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"files":[]}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    setProjectScope({ scope_id: 'old-scope', workspace_id: 'old', repo_prefix: 'old', project_id: '.' })
    await loadFiles(null, '')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/files')
  })

  it('loads hotspot filters through the scoped API endpoint', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"available":true,"hotspots":[]}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadHotspots({ scope_id: 'scope-1', workspace_id: 'ws', repo_prefix: 'repo', project_id: '.' }, 'catalog', { file: 'src/main.go', nodeKind: 'function', entrypointOnly: true, includeExternal: true, limit: 25 })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/hotspots?file=src%2Fmain.go&node_kind=function&entrypoint_only=true&include_external=true&limit=25&scope_id=scope-1&workspace_id=ws&repo_prefix=repo&project_id=.&package=catalog')
  })

  it('loads graph filter types from the active database scope', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"node_kinds":["function"],"edge_kinds":["calls"]}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    setProjectScope({ scope_id: 'scope-1', workspace_id: 'ws', repo_prefix: 'repo', project_id: '.' })
    await loadGraphFilterCatalog(undefined, 'api')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/graph/options?scope_id=scope-1&workspace_id=ws&repo_prefix=repo&project_id=.&package=api')
  })

  it('encodes multi-select graph filters and explicit node visibility choices', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    await loadGraph(25, undefined, '', { nodeKinds: ['function', 'method'], edgeKinds: ['calls'], includeUNRS: false, includeIsolated: true }, '')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/graph/all?limit=25&node_kinds=function%2Cmethod&edge_kinds=calls&include_unrs=false&include_isolated=true')
  })

  it('loads a single source and sink graph', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    setProjectScope({ scope_id: 'scope-1', workspace_id: 'ws', repo_prefix: 'repo', project_id: '.' })
    await loadSourceSinkGraph(['source/a'], ['sink/a'], 400, undefined, { edgeKinds: ['calls'], includeUNRS: true }, '')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/graph/source-sink?limit=400&source_ids=source%2Fa&sink_ids=sink%2Fa&edge_kinds=calls&include_unrs=true&scope_id=scope-1&workspace_id=ws&repo_prefix=repo&project_id=.')
  })

  it('loads a hotspot page through the scoped API endpoint', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"available":true,"hotspots":[],"total":200,"page":2,"page_size":100,"total_pages":2}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    const result = await loadHotspots({ scope_id: 'scope-1', workspace_id: 'ws', repo_prefix: 'repo', project_id: '.' }, 'catalog', { page: 2, pageSize: 100 })
	expect(fetchMock.mock.calls[0][0]).toBe('/api/codegraph/hotspots?page=2&page_size=100&scope_id=scope-1&workspace_id=ws&repo_prefix=repo&project_id=.&package=catalog')
    expect(result.page).toBe(2)
    expect(result.total_pages).toBe(2)
  })
})
