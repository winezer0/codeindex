import type { ResolutionState } from '../../graph_contract'
import type { TypeEvidenceView } from '../../type_evidence_types'

export type GraphShortReference = {
  scope: { namespace: string; snapshot: string }
  value: string
}

export type GraphNode = {
  id: string
  name: string
  qual_name?: string
  package?: string
  kind: string
  file_path: string
  start_line: number
  end_line?: number
  language: string
  start_col?: number
  end_col?: number
  workspace_id?: string
  repo_prefix?: string
  project_id?: string
  scope_id?: string
  matched_field?: 'name' | 'qual_name' | 'file_path'
  match_kind?: 'exact' | 'prefix' | 'contains'
  unit_id?: string
  unit_kind?: string
  signature?: string
  source?: string
  module_class?: string | number
  resolution_state?: string | number
  declaration_origin?: string | number
  call_boundary_kind?: string | number
  type_name?: string
  ecosys?: string
  visibility?: string
  doc?: string
  external?: boolean
  node_meta?: Record<string, unknown>
  access_scope_state?: string
  access_scopes?: Array<Record<string, unknown>>
  view_only?: boolean
  source_code?: string
  arg_count?: string
  contract_id?: string
  contract_type?: string
  contract_role?: string
  contract_symbol_id?: string
  contract_origin?: string
  contract_binding_status?: string
  contract_binding_reason?: string
  contract_meta?: Record<string, unknown>
}

export type CandidateEvidence = {
  candidate_id: string
  supports: CandidateSupport[]
}

export type CandidateSupport = {
  origin?: string
  match_type: string
  resolution_evidence?: string | number
  reason: string
  import_path?: string
  imported_name?: string
}

export type CandidateExclusion = {
  candidate_id: string
  resolution_evidence?: string | number
  reason: string
  detail?: string
}

export type GraphEdge = {
  from: string
  to: string
  kind: string
  source?: string
  file_path?: string
  line?: number
  source_col?: number
  arg_index?: number
  has_arg_index?: boolean
  return_position?: number
  has_return_position?: boolean
	call_site_id?: string
	occurrence_id?: string
	caller_callable?: string
	framework_binding_kind?: string
	framework_registration_id?: string
	framework_runtime_entry_id?: string
	framework_source_contract_id?: string
	framework_target_callable_id?: string
	framework_target_value_id?: string
	framework_target_slot?: number
	has_framework_target_slot?: boolean
	framework_dispatch_id?: string
	framework_binding_status?: string
	framework_binding_evidence?: string
  vias?: string[]
  alias?: string
  origin?: string
  fact_origin?: string
  analysis_revision?: string
  confidence?: number
  confidence_source?: string
  state?: ResolutionState
  resolver_reason?: string
  semantic_source?: string
  candidate_node_ids?: string[]
  candidate_evidence?: CandidateEvidence[]
  candidate_exclusions?: CandidateExclusion[]
  candidate?: boolean
  candidate_status?: string
  resolution_supports?: CandidateSupport[]
  cross_repo?: boolean
  target_module_class?: string | number
  target_resolution_state?: string | number
  target_relation?: string | number
  resolution_evidence?: string | number
  call_boundary_kind?: string | number
  traversal_direction?: string
  resolution_source?: string
}

export type GraphStats = {
  snapshot_identity?: string
  indexed_at?: string
  total_nodes: number
  total_edges: number
  node_kinds?: Record<string, number>
  languages: Record<string, number>
  file_count?: number
  package_count?: number
  internal_package_count?: number
  stdlib_call_package_count?: number
  dependency_call_package_count?: number
  package_stats_exact?: boolean
  entrypoint_count?: number
  entrypoint_count_exact?: boolean
  source_size?: number
  observed_node_kind_count?: number
  unknown_node_kinds?: string[]
  edge_kinds?: Record<string, number>
  node_resolution_states?: Record<string, number>
  edge_resolution_states?: Record<string, number>
  edge_origins?: Record<string, number>
  edge_resolution_sources?: Record<string, number>
  top_packages?: Record<string, number>
  top_files?: Record<string, number>
  top_package_edges?: Record<string, number>
  unresolved_edge_kinds?: Record<string, number>
  top_unresolved_packages?: Record<string, number>
  top_unresolved_files?: Record<string, number>
  top_entrypoint_packages?: Record<string, number>
  top_entrypoint_files?: Record<string, number>
  source_node_count?: number
  sink_node_count?: number
  isolated_node_count?: number
  resolved_edge_count?: number
  unresolved_edge_count?: number
  candidate_evidence_edge_count?: number
  resolved_candidate_evidence_count?: number
  selection_candidate_residue_count?: number
  audit_candidate_evidence_count?: number
  unrs_target_node_count?: number
  call_edge_total?: number
  resolved_call_edge_count?: number
  unresolved_call_edge_count?: number
  exact_catalog_resolved_edge_count?: number
  callable_fallback_resolved_edge_count?: number
  edge_quality_exact?: boolean
  supplement_truncation?: {
    truncated: boolean
    reasons?: string[]
    scanned_nodes?: number
    scanned_edges?: number
  }
}

export type GraphResponse = {
  nodes: GraphNode[]
  edges: GraphEdge[]
  truncated: boolean
}

export type SourceSinkGraphResponse = GraphResponse & {
  node_refs?: Record<string, GraphShortReference>
  source_ids: string[]
  sink_ids: string[]
  paths: {
    path_ref?: GraphShortReference
    source_id: string
    sink_id: string
    node_ids: string[]
    edge_indexes: number[]
  }[]
  path_count: number
  unreachable: boolean
}


export type HotspotFactorDetail = {
  name: string
  value: number
  weight: number
  transform?: string
  contribution: number
}

export type GraphHotspot = {
  external?: boolean
  node: GraphNode
  score: number
  fan_in: number
  fan_out: number
  project_fan_out: number
  external_fan_out: number
  unknown_fan_out: number
  entrypoint_reachable: boolean
  factors: string[]
  factor_details: HotspotFactorDetail[]
}

export type HotspotSortBy = 'score' | 'fan_in' | 'fan_out'

export type HotspotSortOrder = 'asc' | 'desc'

export type HotspotResponse = {
  available: boolean
  reason?: string
  hotspots: GraphHotspot[]
  formula: string
  score_version: string
  generated_at: string
  filter: {
    workspace_id?: string
    repo_prefix?: string
    project_id?: string
    scope_id?: string
    package?: string
    language?: string
    file?: string
    node_kind?: string
    entrypoint_only?: boolean
    include_external?: boolean
    sort_by: HotspotSortBy
    sort_order: HotspotSortOrder
    limit: number
    page: number
    page_size: number
  }
  limit: number
  total: number
  page: number
  page_size: number
  total_pages: number
  has_more: boolean
  total_exact: boolean
  scanned_edges?: number
  reachability_budget?: number
  truncated: boolean
  truncation_reason?: string
}

export type SymbolDetail = {
  node: GraphNode
  callers: GraphNode[]
  callees: GraphNode[]
  caller_edges?: GraphEdge[]
  callee_edges?: GraphEdge[]
  dataflow?: GraphEdge[]
  dataflow_snapshot_identity?: string
  dataflow_truncation?: {
    truncated: boolean
    reasons?: string[]
    scanned_nodes?: number
    scanned_edges?: number
    depth?: number
  }
  source?: {
    file_path: string
    content: string
    start_line: number
    end_line: number
    target_start_line?: number
    target_end_line?: number
    total_lines: number
    truncated: boolean
    next_start_line?: number
  }
  code: string
  errors?: string[]
  type_evidence?: TypeEvidenceView[]
}

export type FileListResponse = {
  snapshot_identity?: string
  files: FileSummary[]
  total: number
  page: number
  page_size: number
  total_pages: number
  total_size: number
  truncated: boolean
  languages: string[]
}

export type FileSummary = {
  path: string
  language: string
  workspace_id: string
  repo_prefix: string
  project_id: string
  scope_id: string
  node_count: number
  size: number
}

export type GraphFilterCatalog = {
  node_kinds: string[]
  edge_kinds: string[]
  callable_node_kinds: string[]
  truncated?: boolean
}

export const graphFlowControl = 'controlflow'

export const graphFlowData = 'dataflow'

export type GraphInfoFlowKinds = {
  [graphFlowControl]?: string[]
  [graphFlowData]?: string[]
}

export type GraphInfoResponse<T> = {
  items: T[]
  total: number
  page: number
  page_size: number
  total_pages: number
  kinds: string[]
  flow_kinds?: GraphInfoFlowKinds
  truncated?: boolean
}

export type EntrypointEvidence = {
  type: string
  detail?: string
  source_node?: string
  edge_kind?: string
}

export type CodeEntrypoint = {
  node: GraphNode
  category: 'function' | 'module' | 'route' | string
  kinds: string[]
  evidence?: EntrypointEvidence[]
}

export type EntrypointResponse = {
  items: CodeEntrypoint[]
  total: number
  total_exact?: boolean
  page: number
  page_size: number
  total_pages: number
  truncated?: boolean
  truncation_reason?: string
}

export type ContractRelation = {
  edge: GraphEdge
  from_node?: GraphNode
  to_node?: GraphNode
}

export type ContractRelations = {
  relations: ContractRelation[]
}

export type SourceLine = { number: number; text: string; target: boolean }

export type SourceResponse = {
  path: string
  target_line: number
  start_line: number
  end_line: number
  lines: SourceLine[]
}
