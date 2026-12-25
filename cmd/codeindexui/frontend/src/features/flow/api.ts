import type { FlowAnchorResolveResponse, FlowResult, FlowSearchResponse } from './types'
import { currentProjectScope, request, scopedPath } from '../../api/client'

// resolveFlowAnchors searches source code and returns graph nodes selectable for flow endpoints.
export function resolveFlowAnchors(input: { source_patterns?: string[]; sink_patterns?: string[]; node_kinds?: string[] }, signal?: AbortSignal, packageFilter = ''): Promise<FlowAnchorResolveResponse> {
  const body = {
    ...input,
    ...(currentProjectScope() || {}),
    ...(packageFilter ? { package: packageFilter } : {}),
  }
  return request('/api/codegraph/flow/anchors/resolve', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal,
  })
}

// loadCallTree retrieves bounded caller or callee paths for one node.
export type FlowPathSort = 'confidence' | 'shortest' | 'longest' | 'original'

export type { DedupPreset as FlowDedupPreset } from '../../dedup_presets'
import type { DedupPreset as FlowDedupPreset } from '../../dedup_presets'

export function loadCallTree(direction: 'callers' | 'callees', roots: string[], depth = 4, maxNodes = 500, signal?: AbortSignal, confidence?: { origins?: string[]; states?: string[] }, packageFilter = '', pathSort: FlowPathSort = 'confidence', dedupPreset: FlowDedupPreset = 'balanced'): Promise<FlowResult> {
  const params = new URLSearchParams({ depth: String(depth), maxNodes: String(maxNodes) })
  roots.filter(Boolean).forEach((root) => params.append('root_ids', root))
	if (confidence?.origins?.length) params.set('origins', confidence.origins.join(','))
  if (confidence?.states?.length) params.set('states', confidence.states.join(','))
  params.set('path_sort', pathSort)
  params.set('result_dedup', dedupPreset)
  return request(scopedPath(`/api/codegraph/flow/${direction}?${params}`, currentProjectScope() ?? null, packageFilter), { signal })
}

// searchFlow retrieves bounded call and optional data-flow paths.
export function searchFlow(input: { from_ids?: string[]; to_ids?: string[]; depth: number; max_paths: number; include_call_flow: boolean; include_data_flow: boolean; origins?: string[]; states?: string[]; data_classifications?: string[]; path_sort?: FlowPathSort; result_dedup?: FlowDedupPreset }, signal?: AbortSignal, packageFilter = ''): Promise<FlowSearchResponse> {
  const body = {
    ...input,
    ...(currentProjectScope() || {}),
    ...(packageFilter ? { package: packageFilter } : {}),
  }
  return request('/api/codegraph/flow/search', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal,
  })
}
