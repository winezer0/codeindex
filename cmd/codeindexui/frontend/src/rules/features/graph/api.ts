import type { SymbolDetail, GraphEdge, SourceResponse } from './types'
import { request } from '../../api/client'
export type SymbolQueryOptions = { depth?: number; includeDataflow?: boolean }
type SymbolResponse = Omit<SymbolDetail, 'dataflow'> & { dataflow?: (GraphEdge & { source_file?: string; resolution_state?: GraphEdge['state'] })[] }
// loadSymbol borrows bounded audit evidence.
export async function loadSymbol(id: string, signal?: AbortSignal, options: SymbolQueryOptions = {}, packageFilter = ''): Promise<SymbolDetail> {
  const params = new URLSearchParams()
  if (options.depth !== undefined) params.set('depth', String(options.depth))
  if (options.includeDataflow !== undefined) params.set('include_dataflow', String(options.includeDataflow))
  if (packageFilter) params.set('package', packageFilter)
  const query = params.toString()
  const result = await request<SymbolResponse>(`/api/security/evidence/symbol/${encodeURIComponent(id)}${query ? `?${query}` : ''}`, { signal })
  return { ...result, dataflow: result.dataflow?.map((edge) => ({ ...edge, file_path: edge.source_file, state: edge.resolution_state })) }
}

// loadSource reads a bounded source excerpt.
export function loadSource(file: string, line: number, context = 3, signal?: AbortSignal): Promise<SourceResponse> {
  const params = new URLSearchParams({ file, line: String(line), context: String(context) })
  return request(`/api/security/evidence/source?${params}`, { signal })
}
