import type { GraphStats } from '../graph/types'

export type SemanticConfig = {
  enable_lsp: boolean
  enable_scip: boolean
  enable_ts_types: boolean
  enable_go_analysis: boolean
  enable_stdlib_callable_fallback: boolean
}

export type GraphProject = {
  workspace_id: string
  repo_prefix: string
  scope_id: string
  project_id: string
  node_count: number
  file_count: number
  languages?: string[]
}

export type ProjectTask = {
  id: string
  state: 'queued' | 'running' | 'cancelling' | 'succeeded' | 'failed' | 'cancelled'
  stage?: string
  root: string
  action: 'load' | 'auto' | 'rebuild'
  include_test_files: boolean
  semantic_config: SemanticConfig
  started_at: string
  finished_at?: string
  cancel_requested_at?: string
  last_progress_at?: string
  last_progress_phase?: string
  cancel_elapsed_ms?: number
  cancel_slow?: boolean
  error?: string
  progress?: ProjectTaskProgress
}

export type ProjectTaskProgress = {
  phase?: string
  operation?: string
  execution?: number
  state?: 'started' | 'running' | 'completed' | 'failed' | 'cancelled'
  completed: number
  total: number
  unit?: string
  percent?: number
  elapsed_ms: number
  operation_elapsed_ms?: number
  eta_ms?: number
  eta_confidence?: 'low' | 'medium' | 'high'
  workers?: number
}

export type Status = {
  ready: boolean
  root?: string
  include_test_files?: boolean
  indexed_at?: string
  database_size?: number
  stats?: GraphStats
  task?: ProjectTask
}
