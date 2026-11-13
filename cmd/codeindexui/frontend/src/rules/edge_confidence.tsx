import type { ResolutionState } from './graph_contract'
import { useI18n } from './i18n'
import { ResolutionStates } from './graph_contract'

// formatConfidence formats a query-derived confidence value for display.
export function formatConfidence(confidence: number | undefined, unknown: string): string {
  if (confidence === undefined || !Number.isFinite(confidence) || confidence <= 0) return unknown
  return `${Math.round(confidence * 100)}%`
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
