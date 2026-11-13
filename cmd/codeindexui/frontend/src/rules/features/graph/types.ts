import type { Evidence } from '../audit/types'
import type { ResolutionState } from '../../graph_contract'
import type { TypeEvidenceView } from '../../type_evidence_types'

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
  ruleMatch?: Evidence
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

export type SourceLine = { number: number; text: string; target: boolean }

export type SourceResponse = {
  path: string
  target_line: number
  start_line: number
  end_line: number
  lines: SourceLine[]
}
