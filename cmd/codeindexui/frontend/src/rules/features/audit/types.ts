import type { AuditGraphPath, AuditGraphPathNode, FlowGapEvidence, FullValueFlowStatus, FlowPairResult } from '../flow/types'

export type Evidence = {
  role: string
  type: string
  dimension?: string
  pattern?: string
  matched_text?: string
  path_id?: string
  anchor_node_id?: string
  summary?: string
  snippet?: string
  location?: {
    file_path?: string
    line_start?: number
    line_end?: number
    symbol?: string
  }
  graph_path?: AuditGraphPath
  graph_nodes?: Record<string, AuditGraphPathNode>
}

export type Candidate = {
  id: string
  status: string
  type: string
  class_id?: string
  rule_id?: string
  rule_name?: string
  rule_type?: string
  locate?: 'NODE' | 'CODE' | string
  query_shape?: 'pair' | 'source_only' | 'sink_only' | string
  source_proven?: boolean
  evidence_status?: string
  call_path?: string
  evidence_kind?: string
  claimed_type?: string
  severity?: string
  claimed_severity?: string
  cwe?: string
  location: {
    file_path: string
    line_start: number
    line_end: number
    symbol?: string
  }
  evidence?: Evidence[]
  data_flow?: string
  repair?: string
  confidence?: { label: string; numeric: number }
}

export const GRAPH_QUERY_INCOMPLETE = 'graph_query_incomplete'
export const RULE_EXECUTION_INCOMPLETE = 'rule_execution_incomplete'

export type QueryTruncation = {
  truncated: boolean
  reasons?: string[] | null
  scanned_nodes?: number
  scanned_edges?: number
}

export type NativeFlowDiagnostic = {
  coverage_limited?: boolean
  truncated?: boolean
  truncation_reasons?: string[] | null
  gaps?: FlowGapEvidence[] | null
  pairs?: FlowPairResult[] | null
}

export type NativeExecutionDiagnostic = {
  pair?: NativeFlowDiagnostic | null
  neighborhood?: NativeFlowDiagnostic | null
}

export type IncompleteAnalysis = {
  engine: string
  rule_id?: string
  rule_name?: string
  code: string
  message?: string
  revision?: string
  evidence?: {
    discovery?: QueryTruncation | null
    node?: NativeExecutionDiagnostic | null
    code?: { flows?: NativeExecutionDiagnostic[] | null } | null
    evidence?: {
      gaps?: FlowGapEvidence[] | null
      truncation?: { truncated: boolean; reasons?: string[] }
      degraded_reasons?: string[] | null
      full_value_flow_status?: FullValueFlowStatus | null
    }
    pairs?: FlowPairResult[] | null
  }
}

export type AuditReport = {
  metadata?: { completed_at?: string; include_test_files?: boolean }
  summary: string
  rules?: SecurityRule[]
  candidates?: { candidates?: Candidate[] }
  incomplete_analyses?: IncompleteAnalysis[]
}

export type ScanResponse = {
  report: AuditReport
  partial_error?: string
}

export type PathRetention = 'semantic_dedup' | 'highest_confidence' | 'covered_path_dedup' | 'node_edge_dedup'

export type SecurityRule = {
  id?: string
  created_at?: string
  updated_at?: string
  origin?: 'builtin' | 'user'
  overridden?: boolean
  builtin_changed?: boolean
  builtin_base_revision?: string
  builtin_revision?: string
  disabled?: boolean
  revision?: string
  name: string
  description: string
  severity: string
  category: string
  match: string
  confirmation_kind: string
  locate?: 'NODE' | 'CODE' | string
  languages?: string[]
  suffixes?: string[]
  sources?: string[]
  sinks?: string[]
  source_filters?: RuleEndpointFilters
  sink_filters?: RuleEndpointFilters
  sanitizers?: string[]
  gadgets?: string[]
  max_depth?: number
  edge_filters?: RuleEdgeFilters
    test_cases?: RuleTestCase[]
    content_hash?: string
  }

export type RuleTestCase = {
    name: string
    expect: 'match' | 'no_match'
    language?: string
    files: RuleTestFile[]
  }

export type RuleTestFile = { path: string; content: string; fixture?: string }

export type RuleEndpointFilters = { kinds?: string[]; packages?: string[] }

export type RuleEdgeFilters = { kinds?: string[]; origins?: string[] }
