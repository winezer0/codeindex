import type { GraphResponse, SourceSinkGraphResponse, GraphFilterCatalog, SymbolDetail, GraphEdge, GraphNode, FileListResponse, GraphInfoResponse, EntrypointResponse, ContractRelations, SourceResponse, GraphStats, HotspotSortBy, HotspotSortOrder, HotspotResponse } from './types'
import { request, scopedPath, currentProjectScope } from '../../api/client'
import type { ProjectScopeFilter } from '../../api/client'
import type { ImportBinding, ImportBindingResponse } from '../../import_types'

export type FileQueryOptions = {
  query?: string
  language?: string
  sort?: string
  order?: 'asc' | 'desc'
  page?: number
  pageSize?: number
  signal?: AbortSignal
}

export type GraphFilterOptions = {
  nodeKinds?: string[]
  edgeKinds?: string[]
  includeUNRS?: boolean
  includeIsolated?: boolean
}

export function loadGraph(limit = 400, signal?: AbortSignal, query = '', filters: GraphFilterOptions = {}, packageFilter = ''): Promise<GraphResponse> {
  const params = new URLSearchParams({ limit: String(limit) })
  if (query.trim()) params.set('q', query.trim())
  if (filters.nodeKinds !== undefined) params.set('node_kinds', filters.nodeKinds.join(','))
  if (filters.edgeKinds !== undefined) params.set('edge_kinds', filters.edgeKinds.join(','))
  if (filters.includeUNRS !== undefined) params.set('include_unrs', String(filters.includeUNRS))
  if (filters.includeIsolated !== undefined) params.set('include_isolated', String(filters.includeIsolated))
  return request(scopedPath(`/api/codegraph/graph/all?${params}`, currentProjectScope() ?? null, packageFilter), { signal })
}

export function loadSourceSinkGraph(sourceIDs: string[] = [], sinkIDs: string[] = [], limit = 400, signal?: AbortSignal, filters: GraphFilterOptions = {}, packageFilter = ''): Promise<SourceSinkGraphResponse> {
  const params = new URLSearchParams({ limit: String(limit) })
  sourceIDs.filter(Boolean).forEach((id) => params.append('source_ids', id.trim()))
  sinkIDs.filter(Boolean).forEach((id) => params.append('sink_ids', id.trim()))
  if (filters.nodeKinds !== undefined) params.set('node_kinds', filters.nodeKinds.join(','))
  if (filters.edgeKinds !== undefined) params.set('edge_kinds', filters.edgeKinds.join(','))
  if (filters.includeUNRS !== undefined) params.set('include_unrs', String(filters.includeUNRS))
  if (filters.includeIsolated !== undefined) params.set('include_isolated', String(filters.includeIsolated))
  return request(scopedPath(`/api/codegraph/graph/source-sink?${params}`, currentProjectScope() ?? null, packageFilter), { signal })
}

export async function loadGraphFilterCatalog(scope?: ProjectScopeFilter | null, packageFilter = '', signal?: AbortSignal): Promise<GraphFilterCatalog> {
  const result = await request<GraphFilterCatalog>(scopedPath('/api/codegraph/graph/options', scope === undefined ? (currentProjectScope() ?? null) : scope, packageFilter), { signal })
  return { node_kinds: result.node_kinds || [], edge_kinds: result.edge_kinds || [], callable_node_kinds: result.callable_node_kinds || [], truncated: Boolean(result.truncated) }
}

export type SymbolQueryOptions = {
  depth?: number
  includeDataflow?: boolean
}

export type PackageOptions = { packages: string[] }

// loadPackageOptions loads package names available in the selected project scope.
export function loadPackageOptions(scope?: ProjectScopeFilter | null, signal?: AbortSignal): Promise<PackageOptions> {
  const selectedScope = scope === undefined ? (currentProjectScope() ?? null) : scope
  return request(scopedPath('/api/codegraph/packages', selectedScope), { signal })
}

type SymbolResponse = Omit<SymbolDetail, 'dataflow'> & {
  dataflow?: (GraphEdge & { source_file?: string; resolution_state?: GraphEdge['state'] })[]
}

// loadSymbol maps native local evidence into display fields while preserving its original attributes.
export async function loadSymbol(id: string, signal?: AbortSignal, options: SymbolQueryOptions = {}, packageFilter = ''): Promise<SymbolDetail> {
  const params = new URLSearchParams()
  if (options.depth !== undefined) params.set('depth', String(options.depth))
  if (options.includeDataflow !== undefined) params.set('include_dataflow', String(options.includeDataflow))
  const query = params.toString()
  const result = await request<SymbolResponse>(scopedPath(`/api/codegraph/symbol/${encodeURIComponent(id)}${query ? `?${query}` : ''}`, currentProjectScope() ?? null, packageFilter), { signal })
  return { ...result, dataflow: result.dataflow?.map((edge) => ({ ...edge, file_path: edge.source_file, state: edge.resolution_state })) }
}

// searchNodes resolves user text to selectable graph nodes.
export function searchNodes(query: string, limit = 20, signal?: AbortSignal, packageFilter = '', nodeKinds: string[] = []): Promise<GraphNode[]> {
  const params = new URLSearchParams({ q: query, limit: String(limit) })
  params.set('node_kinds', nodeKinds.join(','))
  return request(scopedPath(`/api/codegraph/search?${params}`, currentProjectScope() ?? null, packageFilter), { signal })
}

// loadFiles retrieves a paginated, filtered file summary for one project scope.
export async function loadFiles(scope?: ProjectScopeFilter | null, packageFilter = '', options: FileQueryOptions = {}): Promise<FileListResponse> {
  const effectiveScope = scope === undefined ? (currentProjectScope() ?? null) : scope
  const params = new URLSearchParams()
  if (options.query) params.set('q', options.query)
  if (options.language) params.set('language', options.language)
  if (options.sort) params.set('sort', options.sort)
  if (options.order) params.set('order', options.order)
  if (options.page) params.set('page', String(options.page))
	if (options.pageSize) params.set('pageSize', String(options.pageSize))
  const result = await request<FileListResponse>(scopedPath(`/api/codegraph/files${params.toString() ? `?${params}` : ''}`, effectiveScope, packageFilter), { signal: options.signal })
  return { snapshot_identity: result.snapshot_identity, files: result.files || [], total: result.total || 0, page: result.page || 1, page_size: result.page_size || 25, total_pages: result.total_pages || 1, total_size: result.total_size || 0, truncated: Boolean(result.truncated), languages: result.languages || [] }
}

export type GraphInfoQueryOptions = {
  query?: string
  kind?: string
  includeUNRS?: boolean
  page?: number
  pageSize?: number
  signal?: AbortSignal
}

async function loadGraphInfo<T>(path: string, scope: ProjectScopeFilter | null | undefined, packageFilter: string, options: GraphInfoQueryOptions): Promise<GraphInfoResponse<T>> {
  const params = new URLSearchParams()
  if (options.query?.trim()) params.set('q', options.query.trim())
  if (options.kind) params.set('kind', options.kind)
  if (options.includeUNRS !== undefined) params.set('include_unrs', String(options.includeUNRS))
  if (options.page) params.set('page', String(options.page))
	if (options.pageSize) params.set('pageSize', String(options.pageSize))
  const query = params.toString()
  const separator = path.includes('?') ? '&' : '?'
  const result = await request<GraphInfoResponse<T>>(scopedPath(query ? `${path}${separator}${query}` : path, scope === undefined ? (currentProjectScope() ?? null) : scope, packageFilter), { signal: options.signal })
  return { items: result.items || [], total: result.total || 0, page: result.page || 1, page_size: result.page_size || 25, total_pages: result.total_pages || 1, kinds: result.kinds || [], flow_kinds: result.flow_kinds || {}, truncated: Boolean(result.truncated) }
}

export function loadNodes(scope?: ProjectScopeFilter | null, packageFilter = '', options: GraphInfoQueryOptions = {}): Promise<GraphInfoResponse<GraphNode>> {
  return loadGraphInfo<GraphNode>('/api/codegraph/nodes', scope, packageFilter, options)
}

export type EntrypointQueryOptions = {
  language?: string
  includeTests?: boolean
  page?: number
  pageSize?: number
  signal?: AbortSignal
}

export function loadEntrypoints(scope?: ProjectScopeFilter | null, packageFilter = '', options: EntrypointQueryOptions = {}): Promise<EntrypointResponse> {
  const params = new URLSearchParams()
  if (options.language?.trim()) params.set('language', options.language.trim())
  if (options.includeTests) params.set('include_tests', 'true')
  if (options.page) params.set('page', String(options.page))
  if (options.pageSize) params.set('page_size', String(options.pageSize))
  return request<EntrypointResponse>(scopedPath(`/api/codegraph/entrypoints?${params}`, scope === undefined ? (currentProjectScope() ?? null) : scope, packageFilter), { signal: options.signal })
}

export function loadEdges(scope?: ProjectScopeFilter | null, packageFilter = '', options: GraphInfoQueryOptions = {}): Promise<GraphInfoResponse<GraphEdge>> {
  return loadGraphInfo<GraphEdge>('/api/codegraph/edges', scope, packageFilter, options)
}

export function loadUNRS(scope?: ProjectScopeFilter | null, packageFilter = '', mode: 'nodes' | 'edges' = 'nodes', options: GraphInfoQueryOptions = {}): Promise<GraphInfoResponse<GraphNode | GraphEdge>> {
  return loadGraphInfo<GraphNode | GraphEdge>(`/api/codegraph/unrs?mode=${mode}`, scope, packageFilter, options)
}

export function loadContractRelations(scope?: ProjectScopeFilter | null, packageFilter = '', signal?: AbortSignal): Promise<ContractRelations> {
  return request<ContractRelations>(scopedPath('/api/codegraph/contracts/relations', scope === undefined ? (currentProjectScope() ?? null) : scope, packageFilter), { signal })
}

export function loadSource(file: string, line: number, context = 3, signal?: AbortSignal): Promise<SourceResponse> {
  const params = new URLSearchParams({ file, line: String(line), context: String(context) })
  return request(`/api/codegraph/source?${params}`, { signal })
}

// loadImportBindings retrieves source-ordered imports for one file and project scope.
export function loadImportBindings(file: string, scope?: ProjectScopeFilter | null, signal?: AbortSignal): Promise<ImportBinding[]> {
  const params = new URLSearchParams({ file })
  const effectiveScope = scope === undefined ? (currentProjectScope() ?? null) : scope
  return request<ImportBinding[]>(scopedPath(`/api/codegraph/imports?${params}`, effectiveScope), { signal })
}

export type ImportBindingQueryOptions = {
  page?: number
  pageSize?: number
  language?: string
  unitID?: string
  signal?: AbortSignal
}

// loadProjectImportBindings retrieves all import bindings in the active project scope.
export function loadProjectImportBindings(scope?: ProjectScopeFilter | null, packageFilter = '', options: ImportBindingQueryOptions = {}): Promise<ImportBindingResponse> {
  const params = new URLSearchParams()
  if (options.page) params.set('page', String(options.page))
  if (options.pageSize) params.set('page_size', String(options.pageSize))
  if (options.language) params.set('language', options.language)
  if (options.unitID) params.set('unit_id', options.unitID)
  const suffix = params.toString() ? `?${params}` : ''
  return request<ImportBindingResponse>(scopedPath(`/api/codegraph/imports/all${suffix}`, scope === undefined ? (currentProjectScope() ?? null) : scope, packageFilter), { signal: options.signal })
}

// loadStats retrieves statistics using the same scope and package filters as data views.
export function loadStats(scope?: ProjectScopeFilter | null, packageFilter = '', signal?: AbortSignal): Promise<GraphStats> {
  const effectiveScope = scope === undefined ? (currentProjectScope() ?? null) : scope
  return request(scopedPath('/api/codegraph/stats', effectiveScope, packageFilter), { signal })
}

export type HotspotQueryOptions = {
	includeExternal?: boolean
  sortBy?: HotspotSortBy
  sortOrder?: HotspotSortOrder
  file?: string
  nodeKind?: string
  entrypointOnly?: boolean
  limit?: number
  page?: number
  pageSize?: number
  signal?: AbortSignal
}

// loadHotspots retrieves explainable structural audit priorities for one graph scope.
export async function loadHotspots(scope?: ProjectScopeFilter | null, packageFilter = '', options: HotspotQueryOptions = {}): Promise<HotspotResponse> {
  const effectiveScope = scope === undefined ? (currentProjectScope() ?? null) : scope
  const params = new URLSearchParams()
  if (options.file?.trim()) params.set('file', options.file.trim())
  if (options.nodeKind?.trim()) params.set('node_kind', options.nodeKind.trim())
  if (options.entrypointOnly) params.set('entrypoint_only', 'true')
  if (options.includeExternal) params.set('include_external', 'true')
  if (options.sortBy) params.set('sort_by', options.sortBy)
  if (options.sortOrder) params.set('sort_order', options.sortOrder)
  if (options.page) params.set('page', String(options.page))
  if (options.pageSize) params.set('page_size', String(options.pageSize))
  if (options.limit && !options.pageSize) params.set('limit', String(options.limit))
  const result = await request<HotspotResponse>(scopedPath(`/api/codegraph/hotspots${params.toString() ? `?${params}` : ''}`, effectiveScope, packageFilter), { signal: options.signal })
  const hotspots = result.hotspots || []
  const pageSize = result.page_size || options.pageSize || options.limit || result.limit || 25
  const total = result.total ?? hotspots.length
  return {
    ...result,
    hotspots,
    total,
    page: result.page || options.page || 1,
    page_size: pageSize,
    total_pages: result.total_pages || Math.max(1, Math.ceil(total / pageSize)),
    has_more: Boolean(result.has_more),
    total_exact: result.total_exact ?? !result.truncated,
  }
}
