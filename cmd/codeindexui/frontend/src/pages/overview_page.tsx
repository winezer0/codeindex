import { useEffect, useState } from 'react'

import { loadStats } from '../api'
import { EmptyState, ErrorBanner, Loading, Metric } from '../components'
import type { GraphProject, Status } from '../features/workspace/types'
import type { GraphStats } from '../features/graph/types'
import { formatBytes, formatNumber, formatTimestamp } from '../utils'
import { useI18n } from '../i18n'

type DistributionValue = [string, number]

export function OverviewPage({ status, scope, packageFilter = '' }: { status: Status; scope?: GraphProject; packageFilter?: string }) {
  const { locale, t, labelKind, labelEdge } = useI18n()
  const [stats, setStats] = useState<GraphStats>()
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!status.ready) return
    const controller = new AbortController()
    setLoading(true)
    setError('')
    loadStats(scope ?? null, packageFilter, controller.signal)
      .then(setStats)
      .catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
      .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [status.ready, status.indexed_at, scope?.scope_id, packageFilter])

  const current = stats || status.stats
  if (!status.ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('overview').toLowerCase() })} />
  const charts = overviewCharts(current, t, labelKind, labelEdge)
  return <section className="page page-shell overview-page">
    <div className="page-heading page-header"><div><h1>{t('projectOverview')}</h1><p className="overview-project-path"><span>{status.root}</span><time dateTime={status.indexed_at} title={status.indexed_at || t('unknown')}>{t('indexTime')}: {formatTimestamp(status.indexed_at, locale) || t('unknown')}</time></p></div></div>
    <ErrorBanner message={error} />
    {loading && <Loading label={t('loadingProjectMetrics')} />}
    {current?.unknown_node_kinds && current.unknown_node_kinds.length > 0 && <div className="notice">{t('unknownNodeKinds', { value: current.unknown_node_kinds.join(', ') })}</div>}
    {current?.supplement_truncation?.truncated && <div className="notice">{t('overviewStatsTruncated')}</div>}
	{current?.edge_quality_exact === false && <div className="notice">{t('edgeQualityInexact')}</div>}
	{current?.entrypoint_count_exact === false && <div className="notice">{t('entrypointCountTruncated')}</div>}
    {current?.package_stats_exact === false && <div className="notice">{t('packageStatsInexact')}</div>}
    <div className="page-content overview-content"><section className="overview-metric-group"><h2>{t('projectScale')}</h2><div className="metrics overview-metrics">
      <Metric label={t('sourceSize')} value={formatBytes(current?.source_size ?? 0)} />
      <Metric label={t('databaseSize')} value={formatBytes(status.database_size ?? 0)} />
      <Metric label={t('files')} value={formatNumber(current?.file_count)} />
      <Metric label={t('identifiedPackages')} value={formatNumber(current?.package_count)} />
      <Metric label={t('internalPackages')} value={formatNumber(current?.internal_package_count)} />
      <Metric label={t('stdlibCallPackages')} value={formatNumber(current?.stdlib_call_package_count)} tone="info" />
      <Metric label={t('dependencyCallPackages')} value={formatNumber(current?.dependency_call_package_count)} />
      <Metric label={t('codeEntrypoints')} value={formatNumber(current?.entrypoint_count)} tone="info" />
      <Metric label={t('nodes')} value={formatNumber(current?.total_nodes)} />
      <Metric label={t('edges')} value={formatNumber(current?.total_edges)} />
      <Metric label={t('graphSources')} value={formatNumber(current?.source_node_count)} tone="info" />
      <Metric label={t('graphSinks')} value={formatNumber(current?.sink_node_count)} tone="info" />
      <Metric label={t('isolatedNodes')} value={formatNumber(current?.isolated_node_count)} tone="warning" />
      <Metric label={t('unrsNodes')} value={formatNumber(current?.unrs_target_node_count)} tone="danger" />
    </div></section>
    <section className="overview-metric-group"><h2>{t('overallEdgeQuality')}</h2><div className="metrics overview-metrics">
      <Metric label={t('resolvedEdges')} value={formatNumber(current?.resolved_edge_count)} tone="info" />
      <Metric label={t('unresolvedEdges')} value={formatNumber(current?.unresolved_edge_count)} tone="danger" />
      <Metric label={t('edgeCoverage')} value={edgeCoverage(current, t)} tone={edgeCoverageTone(current)} help={ratioHelp(t, 'helpEdgeCoverage', current?.resolved_edge_count || 0, edgeTotal(current))} />
      <Metric label={t('resolvedCallEdges')} value={formatNumber(current?.resolved_call_edge_count)} tone="info" />
      <Metric label={t('unresolvedCallEdges')} value={formatNumber(current?.unresolved_call_edge_count)} tone="danger" />
      <Metric label={t('callCoverage')} value={callCoverage(current, t)} tone="info" help={ratioHelp(t, 'helpCallCoverage', current?.resolved_call_edge_count || 0, current?.call_edge_total || 0)} />
      <Metric label={t('exactResolvedEdges')} value={formatNumber(current?.exact_catalog_resolved_edge_count)} tone="info" />
      <Metric label={t('exactResolvedRate')} value={qualityRatio(current, current?.exact_catalog_resolved_edge_count, current?.resolved_edge_count, t)} tone="info" help={ratioHelp(t, 'helpExactResolvedRate', current?.exact_catalog_resolved_edge_count || 0, current?.resolved_edge_count || 0)} />
      <Metric label={t('fallbackResolvedEdges')} value={formatNumber(current?.callable_fallback_resolved_edge_count)} tone="warning" />
      <Metric label={t('fallbackResolvedRate')} value={qualityRatio(current, current?.callable_fallback_resolved_edge_count, current?.resolved_edge_count, t)} tone="warning" help={ratioHelp(t, 'helpFallbackResolvedRate', current?.callable_fallback_resolved_edge_count || 0, current?.resolved_edge_count || 0)} />
      <Metric label={t('candidateEvidenceEdges')} value={formatNumber(current?.candidate_evidence_edge_count)} tone="warning" />
	  <Metric label={t('selectionCandidateResidue')} value={formatNumber(current?.selection_candidate_residue_count)} tone="danger" />
	  <Metric label={t('auditCandidateEvidence')} value={formatNumber(current?.audit_candidate_evidence_count)} tone="info" />
      <Metric label={t('candidateEvidenceRate')} value={unresolvedSubsetRatio(current, current?.candidate_evidence_edge_count, t)} tone="warning" help={ratioHelp(t, 'helpCandidateEvidenceRate', current?.candidate_evidence_edge_count || 0, current?.unresolved_edge_count || 0)} />
      <Metric label={t('noCandidateUnresolvedEdges')} value={formatNumber(noCandidateUnresolved(current))} tone="danger" />
      <Metric label={t('noCandidateUnresolvedRate')} value={unresolvedSubsetRatio(current, noCandidateUnresolved(current), t)} tone="danger" help={ratioHelp(t, 'helpNoCandidateUnresolvedRate', noCandidateUnresolved(current), current?.unresolved_edge_count || 0)} />
    </div></section>
    <div className="overview-grid">{charts.map((chart) => <Distribution key={chart.title} title={chart.title} values={chart.values} formatLabel={chart.formatLabel} />)}</div></div>
  </section>
}

type OverviewChart = { title: string; values: DistributionValue[]; formatLabel: (value: string) => string }

function overviewCharts(stats: GraphStats | undefined, t: ReturnType<typeof useI18n>['t'], labelKind: ReturnType<typeof useI18n>['labelKind'], labelEdge: ReturnType<typeof useI18n>['labelEdge']): OverviewChart[] {
  return [
    { title: t('nodesByStatus'), values: distribution(stats?.node_resolution_states), formatLabel: (value) => nodeStatusLabel(value, t) },
    { title: t('edgesByResolution'), values: distribution(stats?.edge_resolution_states), formatLabel: (value) => resolutionLabel(value, t) },
    { title: t('edgesByOrigin'), values: distribution(stats?.edge_origins), formatLabel: (value) => value || t('unknown') },
    { title: t('unresolvedEdgesByKind'), values: distribution(stats?.unresolved_edge_kinds), formatLabel: (value) => labelEdge(value) },
    { title: t('topUnresolvedPackages'), values: distribution(stats?.top_unresolved_packages), formatLabel: (value) => value || t('unknown') },
    { title: t('topUnresolvedFiles'), values: distribution(stats?.top_unresolved_files), formatLabel: (value) => value || t('unknown') },
    { title: t('nodesByLanguage'), values: distribution(stats?.languages), formatLabel: (value) => value || t('unknown') },
    { title: t('topPackages'), values: distribution(stats?.top_packages), formatLabel: (value) => value || t('unknown') },
    { title: t('topPackagesByEdges'), values: distribution(stats?.top_package_edges), formatLabel: (value) => value || t('unknown') },
    { title: t('topFiles'), values: distribution(stats?.top_files), formatLabel: (value) => value || t('unknown') },
    { title: t('topEntrypointPackages'), values: distribution(stats?.top_entrypoint_packages), formatLabel: (value) => value || t('unknown') },
    { title: t('topEntrypointFiles'), values: distribution(stats?.top_entrypoint_files), formatLabel: (value) => value || t('unknown') },
    { title: t('nodesByKind'), values: distribution(stats?.node_kinds), formatLabel: (value) => labelKind(value) },
    { title: t('edgesByKind'), values: distribution(stats?.edge_kinds), formatLabel: (value) => labelEdge(value) },
  ]
}

function distribution(values?: Record<string, number>): DistributionValue[] {
  return Object.entries(values || {}).sort(compareDistribution)
}

function compareDistribution(left: DistributionValue, right: DistributionValue) {
  const countDifference = right[1] - left[1]
  if (countDifference !== 0) return countDifference
  return left[0].localeCompare(right[0])
}

function resolutionLabel(value: string, t: ReturnType<typeof useI18n>['t']): string {
  const labels: Record<string, Parameters<typeof t>[0]> = {
    resolved: 'stateResolved', candidate: 'stateCandidate', unresolved: 'stateUnresolved',
    ambiguous: 'stateAmbiguous', missing: 'stateMissing', external: 'stateExternal', unspecified: 'stateUnspecified', unknown: 'unknown',
  }
  return t(labels[value] || 'unknown')
}

function nodeStatusLabel(value: string, t: ReturnType<typeof useI18n>['t']): string {
  if (value === 'unspecified') return t('ordinaryDeclarations')
  return resolutionLabel(value, t)
}

function edgeCoverage(stats: GraphStats | undefined, t: ReturnType<typeof useI18n>['t']): string {
	if (stats?.edge_quality_exact === false) return t('notApplicable')
	const total = edgeTotal(stats)
	if (total === 0) return t('notApplicable')
	return formatPercent(stats?.resolved_edge_count || 0, total)
}

function edgeCoverageTone(stats: GraphStats | undefined): string {
  const total = edgeTotal(stats)
  if (stats?.edge_quality_exact === false || total === 0) return ''
  const percentage = percentValue(stats?.resolved_edge_count || 0, total)
  if (percentage >= 100) return 'info'
  if (percentage >= 95) return 'warning'
  return 'danger'
}

function callCoverage(stats: GraphStats | undefined, t: ReturnType<typeof useI18n>['t']): string {
	if (stats?.edge_quality_exact === false) return t('notApplicable')
	const total = stats?.call_edge_total || 0
	if (total === 0) return t('notApplicable')
	return formatPercent(stats?.resolved_call_edge_count || 0, total)
}

function qualityRatio(stats: GraphStats | undefined, numerator: number | undefined, denominator: number | undefined, t: ReturnType<typeof useI18n>['t']): string {
	if (stats?.edge_quality_exact === false || !denominator) return t('notApplicable')
	return formatPercent(numerator || 0, denominator)
}

function edgeTotal(stats: GraphStats | undefined): number {
  return (stats?.resolved_edge_count || 0) + (stats?.unresolved_edge_count || 0)
}

function formatPercent(numerator: number, denominator: number): string {
  return `${percentValue(numerator, denominator)}%`
}

function percentValue(numerator: number, denominator: number): number {
  return denominator === 0 ? 0 : Math.round(numerator / denominator * 100)
}

function ratioHelp(t: ReturnType<typeof useI18n>['t'], key: Parameters<ReturnType<typeof useI18n>['t']>[0], numerator: number, denominator: number): string {
  return t(key, { numerator, denominator, rate: percentValue(numerator, denominator) })
}

function noCandidateUnresolved(stats: GraphStats | undefined): number {
  return Math.max(0, (stats?.unresolved_edge_count || 0) - (stats?.candidate_evidence_edge_count || 0))
}

function unresolvedSubsetRatio(stats: GraphStats | undefined, numerator: number | undefined, t: ReturnType<typeof useI18n>['t']): string {
	if (stats?.edge_quality_exact === false) return t('notApplicable')
	const unresolved = stats?.unresolved_edge_count || 0
	if (unresolved === 0) return '0%'
	return formatPercent(numerator || 0, unresolved)
}

function Distribution({ title, values, formatLabel }: { title: string; values: DistributionValue[]; formatLabel: (value: string) => string }) {
  const { t } = useI18n()
  const maximum = Math.max(...values.map(([, value]) => value), 1)
  const complexity = values.length > 8 ? ' distribution-complex' : ''
  return <section className={`distribution${complexity}`}><h2>{title}</h2>{values.length === 0 ? <p className="muted">{t('noData')}</p> : values.map(([value, count]) => <div className="distribution-row" key={value}>
    <span title={value}>{formatLabel(value)}</span><div><i style={{ width: `${Math.max(4, count / maximum * 100)}%` }} /></div><strong>{formatNumber(count)}</strong>
  </div>)}</section>
}
