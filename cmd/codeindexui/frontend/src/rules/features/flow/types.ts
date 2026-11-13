import type { GraphNode, GraphEdge } from '../graph/types'
import type { PathClassification, ResolutionState } from '../../graph_contract'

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

export type FlowGapEvidence = {
  id: string
  code: string
  nature?: string
  truncated?: boolean
  scope?: 'root' | 'pair' | 'query'
  from?: string
  to?: string
  breakpoint_node_id?: string
  boundary_edge?: GraphEdge
  diagnostic?: { node_id?: string; code: string; message?: string; file_path?: string; symbol?: string; line?: number; column?: number; count?: number }
}

export type FlowPathCounts = {
  verified: number
  candidate: number
  execution_only: number
}

export type FlowPairResult = {
  source_id: string
  target_id: string
  state: 'found' | 'no_path' | 'incomplete' | 'not_evaluated' | 'source_missing' | 'target_missing' | 'failed'
}
