import type { GraphNode, GraphEdge } from '../graph/types'
import type { FlowProfile, PathClassification, ResolutionState } from '../../graph_contract'

export type FlowPath = {
  id?: string
  nodes: GraphNode[]
  edges: GraphEdge[]
  direction: string
  confidence?: number
  classification?: PathClassification
  confidence_source?: string
  state?: ResolutionState
  root_id?: string
  source_id?: string
  target_id?: string
  entry_evidence?: Array<{
    node_id: string
    kind: string
    name: string
    file_path?: string
    line?: number
    confidence?: number
  }>
}

export type FlowUpgradeStatus = {
  candidate_key: string
  revision?: string
  state: 'upgraded' | 'budget_exhausted' | 'unsupported_mechanism' | 'upgrade_failed' | 'already_attempted' | string
  origin?: string
  capability?: string
  budget?: Record<string, number>
  error?: string
  gap_codes?: string[]
}

export type AuditGraphPathNode = {
  id: string
  name?: string
  qual_name?: string
  package?: string
  kind?: string
  file_path?: string
  start_line?: number
  end_line?: number
  language?: string
}

export type AuditGraphPathEdge = Pick<GraphEdge, 'from' | 'to' | 'kind' | 'origin' | 'vias' | 'confidence' | 'confidence_source'> & {
  source_file?: string
  line?: number
  resolution_state?: string
}

export type AuditGraphPath = {
  id?: string
  node_ids: string[]
  edges?: AuditGraphPathEdge[]
  explanations?: string[]
  confidence?: number
  confidence_source?: string
  state?: ResolutionState
  truncated?: boolean
  lower_bound?: number
}

export type FlowTruncation = { truncated: boolean; reasons?: string[] }

export type FlowResult = {
  coverage_limited: boolean
  call_path_counts?: CallPathCounts
  roots: GraphNode[]
  paths: FlowPath[]
  truncation: FlowTruncation
  lower_bound?: number
  gaps?: string[]
  gap_evidence?: FlowGapEvidence[]
  upgrade_statuses?: FlowUpgradeStatus[]
  path_counts?: FlowPathCounts
  path_counts_scope?: 'shown'
}

export type FlowGapEvidence = {
  nature?: string
  id: string
  code: string
  scope?: 'root' | 'pair' | 'query'
  from?: string
  to?: string
  breakpoint_node_id?: string
  boundary_edge?: GraphEdge
  prefix_node_ids?: string[]
  truncated?: boolean
  diagnostic?: { node_id?: string; code: string; message?: string; file_path?: string; symbol?: string; line?: number; column?: number; count?: number }
}

export type FlowPathCounts = {
  verified: number
  candidate: number
}

export type CallPathCounts = {
  resolved: number
  candidate: number
  unresolved: number
  unknown: number
}

export type CodeFlowLocation = {
  file_path: string
  start_line: number
  start_col?: number
  end_line?: number
  end_col?: number
  role: 'source' | 'sink'
}

export type FlowAnchorCandidate = {
  node: GraphNode
  kind: 'source_match' | 'call_target'
  relation?: 'exact' | 'contained' | 'enclosing' | 'container'
  queryable: boolean
  recommended: boolean
  reason: string
}

export type FlowAnchorOccurrence = {
  pattern_id: string
  role: 'source' | 'sink'
  location: CodeFlowLocation
  code?: string
  status: string
  candidates: FlowAnchorCandidate[]
  gaps?: string[]
}

export type FlowAnchorResolveResponse = {
  occurrences: FlowAnchorOccurrence[]
  gaps?: string[]
  truncated: boolean
}

export type FlowQueryDiagnostics = {
  profile: FlowProfile
  truncation: FlowTruncation
  coverage_limited: boolean
  lower_bound?: number
  gaps?: string[]
  gap_evidence?: FlowGapEvidence[]
  upgrade_statuses?: FlowUpgradeStatus[]
}

export type FlowSearchResponse = {
  include_call_flow?: boolean
  include_data_flow?: boolean
  diagnostics: FlowQueryDiagnostics[]
  call_path_counts?: CallPathCounts
  sources: GraphNode[]
  targets: GraphNode[]
  paths: FlowPath[]
  data_paths?: FlowPath[]
  truncation: FlowTruncation
  lower_bound?: number
  pairs?: FlowPairResult[]
  data_pairs?: FlowPairResult[]
  path_counts?: FlowPathCounts
  path_counts_scope?: 'shown'
}

export type FlowPairResult = {
  source_id: string
  target_id: string
  state: 'found' | 'no_path' | 'incomplete' | 'not_evaluated' | 'source_missing' | 'target_missing' | 'failed'
}
