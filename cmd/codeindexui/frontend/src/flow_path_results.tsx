import { useRef, useState, type CSSProperties } from 'react'
import { Code2, Copy } from 'lucide-react'

import { copyText } from './clipboard'
import { Badge, EmptyState, Modal } from './components'
import { EdgeConfidence, ResolutionStateBadge, formatConfidence } from './edge_confidence'
import { DiagnosticNatures, FlowProfiles, PathClassifications } from './graph_contract'
import { useI18n } from './i18n'
import type { CallPathCounts, FlowGapEvidence, FlowPairResult, FlowPath, FlowPathCounts, FlowQueryDiagnostics, FlowUpgradeStatus } from './features/flow/types'
import type { GraphNode } from './features/graph/types'
import { edgeEndpointLabel, nodeLabel } from './utils'
import { SourceContext } from './source_context'

const noPathGap = 'no_path'
const accessUnprovenGap = 'access_value_flow_unproven'

// gapLocation keeps grouping, summaries, and source reads on the same usable position.
function gapLocation(gap: FlowGapEvidence) {
  return [gap.boundary_edge, gap.diagnostic].find((location) => location?.file_path && location.line && location.line > 0)
    || gap.boundary_edge || gap.diagnostic
}

// groupGapEvidence merges visible locations while retaining every distinct context.
function groupGapEvidence(gaps: FlowGapEvidence[]): FlowGapEvidence[][] {
  const groups = new Map<string, FlowGapEvidence[]>()
  for (const gap of gaps) {
    const location = gapLocation(gap)
    const column = location === gap.boundary_edge ? gap.boundary_edge?.source_col : gap.diagnostic?.column
    const key = JSON.stringify([gap.code, location?.file_path, location?.line, column,
      gap.boundary_edge?.kind, gap.boundary_edge?.from, gap.boundary_edge?.to,
      location?.file_path ? undefined : gap.breakpoint_node_id || gap.id])
    const group = groups.get(key) || []
    group.push(gap)
    groups.set(key, group)
  }
  return [...groups.values()]
}

// FlowGapDetails exposes original evidence beneath one summary per reason and location.
function FlowGapDetails({ gaps, labels }: { gaps: FlowGapEvidence[]; labels: Record<string, string> }) {
  const { t } = useI18n()
  return groupGapEvidence(gaps).map((group) => {
    const gap = group[0]
    const location = gapLocation(gap)
    return <details className="flow-gap-record" key={gap.id || JSON.stringify(gap)}>
      <summary>{gap.code === accessUnprovenGap && gap.nature === DiagnosticNatures.Filtered ? t('flowFilteredAccessRecord') : labels[gap.code] || gap.code}{location?.file_path ? ` · ${location.file_path}${location.line ? `:${location.line}` : ''}` : ''}{group.length > 1 ? ` · ${t('flowDiagnosticContexts', { count: group.length })}` : ''}</summary>
      <div className="flow-diagnostic-body">
      {[...new Set(group.map((context) => context.scope).filter(Boolean))].map((scope) => <span key={scope}>{{ root: t('flowGapScopeRoot'), pair: t('flowGapScopePair'), query: t('flowGapScopeQuery') }[scope!]}</span>)}
      {gap.boundary_edge && <code>{gap.boundary_edge.kind}: {edgeEndpointLabel(gap.boundary_edge.from)} → {edgeEndpointLabel(gap.boundary_edge.to)}</code>}
      {gap.code === accessUnprovenGap && gap.nature !== DiagnosticNatures.Filtered && <p>{t('flowAccessGapExplanation')}</p>}
      <FlowGapSourceEvidence group={group} />
      </div>
    </details>
  })
}

// FlowGapSourceEvidence keeps source and JSON independently collapsible and loads source lazily.
function FlowGapSourceEvidence({ group }: { group: FlowGapEvidence[] }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const gap = group[0]
  const location = gapLocation(gap)
  const sourceAvailable = Boolean(location?.file_path && location.line && location.line > 0)
  return <><details className="flow-diagnostic-evidence" onToggle={(event) => {
    if (event.target === event.currentTarget) setOpen(event.currentTarget.open)
  }}>
    <summary>{t('sourceContext')}</summary>
    {open && (sourceAvailable ? <SourceContext file={location!.file_path} line={location!.line} showHeading={false} /> : <p>{t('flowDiagnosticSourceMissing')}</p>)}
  </details>
    <details className="flow-diagnostic-evidence"><summary>{t('flowDiagnosticMetadata')}</summary><pre>{JSON.stringify(group.length === 1 ? gap : group, null, 2)}</pre></details>
  </>
}

function nodeLocation(node: GraphNode, unknown: string): string {
  const file = node.file_path.trim()
  const line = node.start_line > 0 ? `${node.start_line}${node.end_line && node.end_line !== node.start_line ? `-${node.end_line}` : ''}` : unknown
  if (file) return `${file}:${line}`
  return node.package || unknown
}

function classificationTone(value: FlowPath['classification']): string {
  if (value === PathClassifications.Verified) return 'success'
  if (value === PathClassifications.Candidate) return 'warning'
  return 'relation'
}

function classificationLabel(path: FlowPath, t: ReturnType<typeof useI18n>['t']): string {
  if (path.classification === PathClassifications.Verified) return t('flowClassificationVerified')
  return t('flowClassificationCandidate')
}

function bindingLabel(edge: FlowPath['edges'][number], t: ReturnType<typeof useI18n>['t']): string {
  if (edge.has_arg_index) return t('flowArgumentSlot', { value: edge.arg_index ?? 0 })
  if (edge.has_return_position) return t('flowReturnSlot', { value: edge.return_position ?? 0 })
  return ''
}

// pathSummary formats one path with its flow type, confidence, nodes, and edges.
function pathSummary(path: FlowPath, flowType: string, confidenceLabel: string, labelKind: ReturnType<typeof useI18n>['labelKind'], labelEdge: ReturnType<typeof useI18n>['labelEdge'], unknown: string, externalDependency: string): string {
  const segments: string[] = []
  path.nodes.forEach((node, index) => {
    const type = labelKind(node.kind)
    const name = nodeLabel(node)
    if (node.external) {
      segments.push(`${type}:${externalDependency}:${name}`)
    } else if (!node.file_path.trim() || node.start_line <= 0) {
      segments.push(`${type}:${unknown}:${name}`)
    } else {
      segments.push(`${type}:${node.file_path}:${node.start_line}:${name}`)
    }
    if (index < path.edges.length) segments.push(labelEdge(path.edges[index].kind))
  })
  return `${flowType} · ${confidenceLabel} ${formatConfidence(path.confidence, unknown)} ${segments.join(' -> ')}`
}

// FlowPathList renders ordered flow paths and windows large result sets.
export function FlowPathList({
  title,
  paths,
  onSelect,
  onSelectEdge,
  showCount = true,
  flowType = title,
  evidenceKind = 'data',
  searchIncomplete = false,
  coverageLimited = false,
}: {
  title: string
  paths: FlowPath[]
  onSelect: (node: GraphNode) => void
  onSelectEdge?: (edge: FlowPath['edges'][number]) => void
  showCount?: boolean
  flowType?: string
  evidenceKind?: 'call' | 'data'
  searchIncomplete?: boolean
  coverageLimited?: boolean
}) {
  const { t, labelKind, labelEdge } = useI18n()
  const rowHeight = 170
  const viewportHeight = 620
  const [scrollTop, setScrollTop] = useState(0)
  const [copyStatus, setCopyStatus] = useState<{ key: string; failed: boolean }>()
  const [groupCopyFailed, setGroupCopyFailed] = useState<boolean>()
  const emptyTitle = evidenceKind === 'data'
    ? (searchIncomplete ? (coverageLimited ? 'noDataPathsBothLimited' : 'noDataPathsSearchUnfinished') : coverageLimited ? 'noDataPathsCoverageLimited' : 'noDataPathsInScope')
    : (searchIncomplete ? 'noCallPathsSearchUnfinished' : coverageLimited ? 'noCallPathsCoverageLimited' : 'noCallPathsInScope')
  if (paths.length === 0) return <EmptyState title={t(emptyTitle)} detail={t('tryAnotherNode')} />
  const renderPath = (path: FlowPath, pathIndex: number, style?: CSSProperties) => (
    <article className="flow-path" key={`${path.direction}-${pathIndex}`} style={style}>
      <div className="flow-path-label">
        {t('pathNumber', { number: pathIndex + 1 })}
        <span className="muted">
          {' '}
          · {t('confidence')} <EdgeConfidence confidence={path.confidence} state={path.state} /> · <ResolutionStateBadge state={path.state} />
          {evidenceKind === 'data' && path.classification && <> · <Badge tone={classificationTone(path.classification)}>{classificationLabel(path, t)}</Badge></>}
        </span>
        <button
          type="button"
          className="flow-copy-path-button"
          title={t('copyPath')}
          onClick={() => {
            const key = `${path.direction}-${pathIndex}`
            void copyText(pathSummary(path, flowType, t('confidence'), labelKind, labelEdge, t('unknownLocation'), t('externalDependency')))
              .then(() => setCopyStatus({ key, failed: false }))
              .catch(() => setCopyStatus({ key, failed: true }))
          }}
        >
          <Copy size={13} />
          {copyStatus?.key === `${path.direction}-${pathIndex}` ? (copyStatus.failed ? t('copyFailed') : t('copied')) : t('copyPath')}
        </button>
      </div>
      {path.entry_evidence && path.entry_evidence.length > 0 && (
        <details className="flow-entry-evidence">
          <summary>{t('entryEvidence', { count: path.entry_evidence.length })}</summary>
          {path.entry_evidence.map((evidence) => (
            <div key={evidence.node_id}>
              {labelKind(evidence.kind)} · {evidence.name || evidence.node_id}
              {evidence.file_path ? ` · ${evidence.file_path}:${evidence.line || t('unknownLocation')}` : ''}
            </div>
          ))}
        </details>
      )}
      <div className="flow-chain">
        {path.nodes.map((node, index) => (
          <span className={'flow-hop'} key={`${node.id}-${index}`}>
            <button onClick={() => onSelect(node)} title={t('viewSource', { name: nodeLabel(node) })}>
              <Code2 size={14} />
              <strong>{nodeLabel(node)}</strong>
              <small>
                {labelKind(node.kind)} · {nodeLocation(node, t('unknownLocation'))}
              </small>
            </button>
            {index < path.edges.length && (
              <button type="button" className="flow-edge-button" onClick={() => onSelectEdge?.(path.edges[index])} aria-label={`${labelEdge(path.edges[index].kind)} ${t('edgeDetail')}`}>
                <Badge tone="relation">
                  {labelEdge(path.edges[index].kind)}{bindingLabel(path.edges[index], t) ? ` · ${bindingLabel(path.edges[index], t)}` : ''} · <EdgeConfidence confidence={path.edges[index].confidence} state={path.edges[index].state} />
                </Badge>
              </button>
            )}
          </span>
        ))}
      </div>
    </article>
  )
  const virtualized = paths.length > 20
  const start = virtualized ? Math.max(0, Math.floor(scrollTop / rowHeight) - 3) : 0
  const end = virtualized ? Math.min(paths.length, Math.ceil((scrollTop + viewportHeight) / rowHeight) + 3) : paths.length
  return (
    <section className="flow-paths">
      <div className="flow-paths-heading">
        <h2>
          {title} {showCount && <span>{paths.length}</span>}
        </h2>
        <button
          type="button"
          className="flow-copy-path-button"
          title={t('copyPaths')}
          onClick={() => {
            const value = paths.map((path) => pathSummary(path, flowType, t('confidence'), labelKind, labelEdge, t('unknownLocation'), t('externalDependency'))).join('\n')
            void copyText(value)
              .then(() => setGroupCopyFailed(false))
              .catch(() => setGroupCopyFailed(true))
          }}
        >
          <Copy size={13} />
          {groupCopyFailed === undefined ? t('copyPaths') : groupCopyFailed ? t('copyFailed') : t('copied')}
        </button>
      </div>
      {virtualized ? (
        <div className="flow-path-viewport" style={{ height: viewportHeight }} onScroll={(event) => setScrollTop(event.currentTarget.scrollTop)}>
          <div className="flow-path-window" style={{ height: paths.length * rowHeight }}>
            {paths.slice(start, end).map((path, offset) => renderPath(path, start + offset, { position: 'absolute', top: (start + offset) * rowHeight, left: 0, right: 0, height: rowHeight - 10 }))}
          </div>
        </div>
      ) : (
        paths.map((path, pathIndex) => renderPath(path, pathIndex))
      )}
    </section>
  )
}

// diagnosticModel shares category counting and content selection across query groups.
function diagnosticModel(query: FlowQueryDiagnostics) {
  const { gaps, gap_evidence: gapEvidence = [], upgrade_statuses: upgradeStatuses = [] } = query
  const uniqueGaps = [...new Set(gaps || [])]
  const simpleGapCodes = new Set(uniqueGaps)
  const detailedGaps = [...new Map(gapEvidence.map((gap) => [gap.id || JSON.stringify(gap), gap])).values()].filter((gap) => {
    if (gap.scope || gap.boundary_edge || gap.diagnostic || gap.truncated) return true
    if (simpleGapCodes.has(gap.code)) return false
    simpleGapCodes.add(gap.code)
    return true
  })
  const isFilteredDiagnostic = (gap: FlowGapEvidence) => gap.nature === DiagnosticNatures.Filtered && !gap.truncated
  const filteredGaps = detailedGaps.filter(isFilteredDiagnostic)
  const filteredIDs = new Set(filteredGaps)
  const warningGaps = detailedGaps.filter((gap) => !filteredIDs.has(gap))
  const warningCodes = uniqueGaps.filter((code) => !gapEvidence.some((gap) => gap.code === code) || gapEvidence.some((gap) => gap.code === code && !isFilteredDiagnostic(gap)))
  const summaryCodes = warningCodes.filter((code) => !warningGaps.some((gap) => gap.code === code))
  const reasons = query.truncation.reasons || []
  const diagnosticCount = new Set([...warningCodes, ...warningGaps.map((gap) => gap.code), ...(query.truncation.truncated ? reasons.length ? reasons : ['truncated'] : []), ...upgradeStatuses.map((status) => status.state)].filter((code) => code !== noPathGap)).size
  return { warningGaps, summaryCodes, filteredGaps, diagnosticCount: diagnosticCount || (query.coverage_limited ? 1 : 0) }
}

// FlowDiagnosticDetails reuses the same evidence renderer for every query profile.
function FlowDiagnosticDetails({ query }: { query: FlowQueryDiagnostics }) {
  const { t } = useI18n()
  const upgradeStatuses = query.upgrade_statuses || []
  const reasonLabels: Record<string, string> = {
    max_depth: t('flowReasonMaxDepth'),
    path_budget: t('flowReasonPathBudget'),
    state_budget: t('flowReasonStateBudget'),
    fanout_budget: t('flowReasonFanoutBudget'),
    max_edges: t('flowReasonMaxEdges'),
    max_nodes: t('flowReasonMaxNodes'),
    max_candidates: t('flowReasonMaxCandidates'),
    max_fanout: t('flowReasonFanoutBudget'),
    cancelled: t('flowReasonCancelled'),
    truncated: t('flowReasonGeneric'),
    callsite_missing: t('flowGapCallSiteMissing'),
    callsite_conflict: t('flowGapCallSiteConflict'),
    source_binding_missing: t('flowGapSourceBindingMissing'),
    slot_conflict: t('flowGapSlotConflict'),
    scope_conflict: t('flowGapScopeConflict'),
    invalid_route_binding: t('flowGapInvalidRouteBinding'),
    async_context_unsupported: t('flowGapAsyncContextUnsupported'),
    callback_context_unsupported: t('flowGapCallbackContextUnsupported'),
    missing_memory_binding: t('flowGapMemoryBindingMissing'),
    [accessUnprovenGap]: t('flowGapAccessValueFlowUnproven'),
    missing_field_binding: t('flowGapFieldBindingMissing'),
    missing_container_binding: t('flowGapContainerBindingMissing'),
    value_binding_budget: t('flowGapValueBindingBudget'),
    value_context_budget: t('flowGapValueContextBudget'),
    value_definition_missing: t('flowGapValueDefinitionMissing'),
    caller_missing: t('flowGapCallerMissing'),
    candidate_scope_unresolved: t('flowGapCandidateScopeUnresolved'),
    candidate_discovery_incomplete: t('flowGapCandidateDiscoveryIncomplete'),
  }
  const stateLabels: Record<string, string> = {
    upgraded: t('flowUpgradePublished'),
    budget_exhausted: t('flowUpgradeBudgetExhausted'),
    unsupported_mechanism: t('flowUpgradeUnsupported'),
    upgrade_failed: t('flowUpgradeFailed'),
    already_attempted: t('flowUpgradeAlreadyAttempted'),
  }
  const { warningGaps, summaryCodes, filteredGaps } = diagnosticModel(query)
  const groups = new Map<string, { label: string; statuses: FlowUpgradeStatus[] }>()
  for (const status of upgradeStatuses) {
    const codes = [...new Set(status.gap_codes || [])].sort()
    const key = JSON.stringify([status.state, status.capability, codes])
    const group = groups.get(key) || {
      label: `${stateLabels[status.state] || status.state}${status.capability ? `/${status.capability}` : ''}${codes.length ? ` [${codes.map((gap) => reasonLabels[gap] || gap).join(', ')}]` : ''}`,
      statuses: [],
    }
    if (!group.statuses.some((prior) => JSON.stringify(prior) === JSON.stringify(status))) group.statuses.push(status)
    groups.set(key, group)
  }
  return <div className="flow-diagnostics">
    {query.truncation.truncated && <p><strong>{t('flowSearchUnfinished')}</strong> · {t('flowSearchUnfinishedExplanation')}{query.truncation.reasons?.length ? ': ' + query.truncation.reasons.map((reason) => reasonLabels[reason] || reason).join(', ') : ''}{query.lower_bound ? ', ' + t('lowerBound', { value: query.lower_bound }) : ''}</p>}
    {query.coverage_limited && <p><strong>{t('flowCoverageLimited')}</strong> · {t('flowCoverageLimitedExplanation')}</p>}
      {summaryCodes.length > 0 && <span>{t('gaps', { value: summaryCodes.map((gap) => (gap === noPathGap ? t('pairNoPath') : reasonLabels[gap] || gap)).join(', ') })}</span>}
      <FlowGapDetails gaps={warningGaps} labels={reasonLabels} />
      {filteredGaps.length > 0 && <details className="flow-diagnostic-group">
        <summary>{t('flowFilteredDetails', { count: filteredGaps.length })}</summary>
        <div className="flow-diagnostic-body">
        <p>{t('flowFilteredExplanation')}</p>
        <FlowGapDetails gaps={filteredGaps} labels={reasonLabels} />
        </div>
      </details>}
      {groups.size > 0 && <details className="flow-diagnostic-group"><summary>{t('flowUpgradeStatus', { value: [...groups.values()].map((group) => `${group.label} ×${group.statuses.length}`).join('; ') })}</summary>
        <div className="flow-diagnostic-body">
        {[...groups.values()].flatMap((group) => group.statuses.map((status, index) => <div key={`${status.candidate_key}:${status.revision}:${index}`}>{status.candidate_key.split('\u0000').filter(Boolean).join(' · ')}: {group.label}{status.revision ? ` (${status.revision})` : ''}{status.error ? ` · ${status.error}` : ''}</div>))}
        </div>
      </details>}
  </div>
}

// FlowDiagnostics keeps one dialog while preserving independent query ownership.
export function FlowDiagnostics({ queries = [], pathCounts, callPathCounts }: { queries?: FlowQueryDiagnostics[]; pathCounts?: FlowPathCounts; callPathCounts?: CallPathCounts }) {
  const { t } = useI18n()
  const [diagnosticsOpen, setDiagnosticsOpen] = useState(false)
  const diagnosticsButton = useRef<HTMLButtonElement>(null)
  const closeDiagnostics = () => { setDiagnosticsOpen(false); diagnosticsButton.current?.focus() }
  const groups = queries
    .map((query) => ({ query, model: diagnosticModel(query) }))
    .filter(({ model }) => model.diagnosticCount > 0 || model.filteredGaps.length > 0)
  const diagnosticCount = groups.reduce((count, group) => count + group.model.diagnosticCount, 0)
  const filteredCount = groups.reduce((count, group) => count + group.model.filteredGaps.length, 0)
  if (!groups.length && !pathCounts && !callPathCounts) return null
  return <div className="flow-result-summary" role="status">
    {groups.length > 0 && <button ref={diagnosticsButton} type="button" className={diagnosticCount ? 'flow-warning-button' : undefined} aria-haspopup="dialog" onClick={() => setDiagnosticsOpen(true)}>{diagnosticCount ? t('flowWarningsButton', { count: diagnosticCount }) : t('flowFilteredButton', { count: filteredCount })}</button>}
    {callPathCounts && <span>{t('flowCallPathCounts', { resolved: callPathCounts.resolved, candidate: callPathCounts.candidate, unresolved: callPathCounts.unresolved })}{callPathCounts.unknown > 0 ? t('flowCallPathUnknownCounts', { unknown: callPathCounts.unknown }) : ''}</span>}
    {pathCounts && <span>{t('flowPathClassifications', { verified: pathCounts.verified, candidate: pathCounts.candidate })}</span>}
    <Modal open={diagnosticsOpen && groups.length > 0} title={t('flowWarningsTitle')} className="flow-warning-modal" onClose={closeDiagnostics} closeLabel={t('scanDiagnosticClose')} footer={<div className="modal-actions"><button type="button" autoFocus onClick={closeDiagnostics}>{t('scanDiagnosticClose')}</button></div>}>
      {groups.map(({ query }) => <section className="flow-diagnostic-group" key={query.profile} aria-label={t(query.profile === FlowProfiles.Call ? 'flowCallQuery' : 'flowDataQuery')}>
        <h3>{t(query.profile === FlowProfiles.Call ? 'flowCallQuery' : 'flowDataQuery')}</h3>
        <FlowDiagnosticDetails query={query} />
      </section>)}
    </Modal>
  </div>
}

// FlowPairDiagnostics summarizes pair-level query states.
export function FlowPairDiagnostics({ pairs = [] }: { pairs?: FlowPairResult[] }) {
  const { t } = useI18n()
  if (pairs.length === 0) return null
  const counts = new Map<string, number>()
  for (const pair of pairs) counts.set(pair.state, (counts.get(pair.state) || 0) + 1)
  const labels: Record<string, string> = {
    found: t('pairFound'),
    no_path: t('pairNoPath'),
    incomplete: t('pairIncomplete'),
    not_evaluated: t('pairNotEvaluated'),
    source_missing: t('pairSourceMissing'),
    target_missing: t('pairTargetMissing'),
    failed: t('pairFailed'),
  }
  return (
    <div className="flow-diagnostics" role="status">
      {[...counts.entries()].map(([state, count]) => (
        <span key={state}>
          {labels[state] || state}: {count}
        </span>
      ))}
    </div>
  )
}
