import type { GraphEdge } from './features/graph/types'
import type { ResolutionState } from './graph_contract'
import { useI18n } from './i18n'
import { ResolutionStates } from './graph_contract'

export type ConfidenceBand = 'high' | 'medium' | 'low' | 'unknown'

// confidenceBand provides one stable visual classification for graph edges.
// Resolution state is intentionally rendered by line style, not color.
export function confidenceBand(confidence: number | undefined): ConfidenceBand {
  if (confidence === undefined || !Number.isFinite(confidence) || confidence <= 0) return 'unknown'
  if (confidence >= 0.85) return 'high'
  if (confidence >= 0.6) return 'medium'
  return 'low'
}

export function confidenceClass(confidence: number | undefined): string {
  return `confidence-${confidenceBand(confidence)}`
}

// formatConfidence formats a query-derived confidence value for display.
export function formatConfidence(confidence: number | undefined, unknown: string): string {
  if (confidence === undefined || !Number.isFinite(confidence) || confidence <= 0) return unknown
  return `${Math.round(confidence * 100)}%`
}

// edgeConfidenceLabel builds the complete relation label used by graph edges.
export function edgeConfidenceLabel(edge: Pick<GraphEdge, 'confidence'>, relation: string, unknown: string): string {
  return `${relation} · ${formatConfidence(edge.confidence, unknown)}`
}

// EdgeConfidence renders a confidence value without deriving a second score.
export function EdgeConfidence({ confidence, state, className = '' }: { confidence?: number; state?: ResolutionState; className?: string }) {
  const { t } = useI18n()
  return <span className={className} data-state={state}>{formatConfidence(confidence, t('unknown'))}</span>
}

// ResolutionStateBadge renders the public edge resolution state consistently.
export function ResolutionStateBadge({ state }: { state?: ResolutionState }) {
  const { t } = useI18n()
	const label = state === ResolutionStates.Resolved ? t('stateResolved') : state === ResolutionStates.Candidate ? t('stateCandidate') : state === ResolutionStates.Unresolved ? t('stateUnresolved') : t('unknown')
  return <span className={`resolution-state state-${state || 'unknown'}`}>{label}</span>
}
