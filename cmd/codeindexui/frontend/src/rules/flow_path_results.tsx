import { useState, type CSSProperties } from 'react'
import { Code2, Copy } from 'lucide-react'

import { copyText } from './clipboard'
import { Badge, EmptyState } from './components'
import { EdgeConfidence, ResolutionStateBadge, formatConfidence } from './edge_confidence'
import { PathClassifications } from './graph_contract'
import { useI18n } from './i18n'
import type { FlowGapEvidence, FlowPairResult, FlowPath, FlowPathCounts, FlowUpgradeStatus } from './features/flow/types'
import type { GraphNode } from './features/graph/types'
import { nodeLabel } from './utils'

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
  if (path.classification === PathClassifications.Candidate) return t('flowClassificationCandidate')
  return t('flowClassificationExecutionOnly')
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
}: {
  title: string
  paths: FlowPath[]
  onSelect: (node: GraphNode) => void
  onSelectEdge?: (edge: FlowPath['edges'][number]) => void
  showCount?: boolean
  flowType?: string
}) {
  const { t, labelKind, labelEdge } = useI18n()
  const rowHeight = 170
  const viewportHeight = 620
  const [scrollTop, setScrollTop] = useState(0)
  const [copyStatus, setCopyStatus] = useState<{ key: string; failed: boolean }>()
  const [groupCopyFailed, setGroupCopyFailed] = useState<boolean>()
  if (paths.length === 0) return <EmptyState title={t('noPaths', { title: title.toLowerCase() })} detail={t('tryAnotherNode')} />
  const renderPath = (path: FlowPath, pathIndex: number, style?: CSSProperties) => (
    <article className="flow-path" key={`${path.direction}-${pathIndex}`} style={style}>
      <div className="flow-path-label">
        {t('pathNumber', { number: pathIndex + 1 })}
        <span className="muted">
          {' '}
          · {t('confidence')} <EdgeConfidence confidence={path.confidence} state={path.state} /> · <ResolutionStateBadge state={path.state} />
          {path.classification && <> · <Badge tone={classificationTone(path.classification)}>{classificationLabel(path, t)}</Badge></>}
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
          <span className={`flow-hop${node.ruleMatch ? ' rule-match-hop' : ''}`} key={`${node.id}-${index}`}>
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

// FlowDiagnostics renders truncation and gap information from query evidence.
export function FlowDiagnostics({ truncated, lowerBound, truncationReason, gaps, gapEvidence = [], upgradeStatuses = [], pathCounts }: { truncated: boolean; lowerBound?: number; truncationReason?: string; gaps?: string[]; gapEvidence?: FlowGapEvidence[]; upgradeStatuses?: FlowUpgradeStatus[]; pathCounts?: FlowPathCounts }) {
  const { t } = useI18n()
  if (!truncated && (!gaps || gaps.length === 0) && gapEvidence.length === 0 && upgradeStatuses.length === 0 && !pathCounts) return null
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
    access_value_flow_unproven: t('flowGapAccessValueFlowUnproven'),
    missing_field_binding: t('flowGapFieldBindingMissing'),
    missing_container_binding: t('flowGapContainerBindingMissing'),
    value_binding_budget: t('flowGapValueBindingBudget'),
    value_context_budget: t('flowGapValueContextBudget'),
    value_definition_missing: t('flowGapValueDefinitionMissing'),
    caller_missing: t('flowGapCallerMissing'),
    candidate_scope_unresolved: t('flowGapCandidateScopeUnresolved'),
  }
  const label = truncationReason ? reasonLabels[truncationReason] || truncationReason : ''
  return (
    <div className="flow-diagnostics" role="status">
      {truncated && (
        <span>
          {t('flowTruncated')}
          {label ? `: ${label}` : ''}
          {lowerBound ? `, ${t('lowerBound', { value: lowerBound })}` : ''}
        </span>
      )}
      {gaps && gaps.length > 0 && <span>{t('gaps', { value: gaps.map((gap) => (gap === 'no_path' ? t('pairNoPath') : reasonLabels[gap] || gap)).join(', ') })}</span>}
      {gapEvidence.map((gap) => <span key={gap.id}>{reasonLabels[gap.code] || gap.code} · {gap.scope ? ({ root: t('flowGapScopeRoot'), pair: t('flowGapScopePair'), query: t('flowGapScopeQuery') }[gap.scope]) : ''}{gap.boundary_edge ? ` · ${gap.boundary_edge.kind}: ${gap.boundary_edge.from} → ${gap.boundary_edge.to}${gap.boundary_edge.file_path ? ` (${gap.boundary_edge.file_path}:${gap.boundary_edge.line || 0})` : ''}` : ''}</span>)}
      {upgradeStatuses.length > 0 && <span>{t('flowUpgradeStatus', { value: upgradeStatuses.map((status) => `${status.state}${status.capability ? `/${status.capability}` : ''}${status.gap_codes?.length ? ` [${status.gap_codes.map((gap) => reasonLabels[gap] || gap).join(', ')}]` : ''}`).join(', ') })}</span>}
      {pathCounts && <span>{t('flowPathClassifications', { verified: pathCounts.verified, candidate: pathCounts.candidate, executionOnly: pathCounts.execution_only })}</span>}
    </div>
  )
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
