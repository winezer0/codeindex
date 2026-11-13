import type { IncompleteAnalysis, NativeExecutionDiagnostic, NativeFlowDiagnostic } from '../features/audit/types'
import type { FlowGapEvidence } from '../features/flow/types'
import { DiagnosticNatures, FlowPairStates } from '../graph_contract'
import type { MessageKey } from '../i18n'
import { edgeEndpointLabel } from '../utils'

const Stage = {
  Discovery: 'scanDiagnosticDiscovery', Graph: 'scanDiagnosticGraphQuery',
  NodePair: 'scanDiagnosticNodePair', NodeNeighborhood: 'scanDiagnosticNodeNeighborhood',
  CodePair: 'scanDiagnosticCodePair', CodeNeighborhood: 'scanDiagnosticCodeNeighborhood',
  Other: 'scanDiagnosticOtherStage',
} as const satisfies Record<string, MessageKey>
const Kind = { Budget: 'budget', Missing: 'missing', Failed: 'failed', Normal: 'normal' } as const
type DiagnosticKind = typeof Kind[keyof typeof Kind]
type StageKey = typeof Stage[keyof typeof Stage]
export type DiagnosticOccurrence = { identity: string; file: string; line: number; column: number; from: string; to: string }
export type DiagnosticGroup = { key: string; label: MessageKey; stage: StageKey; scope: MessageKey; kind: DiagnosticKind; occurrences: DiagnosticOccurrence[] }
export type RuleDiagnostics = { key: string; id?: string; name?: string; groups: DiagnosticGroup[]; statistics: { stage: StageKey; nodes: number; edges: number }[] }

const labels: Record<string, MessageKey> = {
  max_nodes: 'flowReasonMaxNodes', max_edges: 'flowReasonMaxEdges', max_candidates: 'flowReasonMaxCandidates',
  max_depth: 'flowReasonMaxDepth', path_budget: 'flowReasonPathBudget', state_budget: 'flowReasonStateBudget',
  fanout_budget: 'flowReasonFanoutBudget', max_fanout: 'flowReasonFanoutBudget',
  value_binding_budget: 'flowGapValueBindingBudget', value_context_budget: 'flowGapValueContextBudget',
  value_definition_missing: 'flowGapValueDefinitionMissing', opaque_value_flow: 'scanDiagnosticOpaqueValueFlow',
  callsite_conflict: 'scanDiagnosticCallBindingConflict', callsite_missing: 'flowGapCallSiteMissing',
  source_binding_missing: 'flowGapSourceBindingMissing', slot_conflict: 'flowGapSlotConflict', scope_conflict: 'flowGapScopeConflict',
  invalid_route_binding: 'flowGapInvalidRouteBinding', async_context_unsupported: 'flowGapAsyncContextUnsupported',
  callback_context_unsupported: 'flowGapCallbackContextUnsupported', missing_memory_binding: 'flowGapMemoryBindingMissing',
  missing_field_binding: 'flowGapFieldBindingMissing', missing_container_binding: 'flowGapContainerBindingMissing',
  caller_missing: 'flowGapCallerMissing', candidate_scope_unresolved: 'flowGapCandidateScopeUnresolved',
  access_value_flow_unproven: 'flowGapAccessValueFlowUnproven', no_path: 'pairNoPath',
  failed: 'scanDiagnosticFailed', incomplete: 'pairIncomplete', not_evaluated: 'pairNotEvaluated',
  source_missing: 'pairSourceMissing', target_missing: 'pairTargetMissing',
  upgraded: 'scanDiagnosticUpgradePublished', budget_exhausted: 'scanDiagnosticTruncated',
  unsupported_mechanism: 'scanDiagnosticOtherLimit', upgrade_failed: 'scanDiagnosticFailed', already_attempted: 'scanDiagnosticUpgradeAttempted',
  truncated: 'scanDiagnosticTruncated', coverage_limited: 'scanDiagnosticLimited',
  rule_execution_incomplete: 'scanDiagnosticExecutionIncomplete', graph_query_incomplete: 'scanDiagnosticQueryIncomplete',
}

// compactEndpoint uses the existing identity formatter without leaking unparsed technical identifiers.
function compactEndpoint(value = ''): string {
  const label = edgeEndpointLabel(value)
  return label.includes('::') || label.length > 120 ? '' : label
}

// occurrence preserves original evidence identity even when several query nodes carry it.
function occurrence(gap: FlowGapEvidence): DiagnosticOccurrence {
  const original = gap.diagnostic
  const edge = gap.boundary_edge
  const file = original?.file_path || edge?.file_path || ''
  const line = original?.line || edge?.line || 0
  const column = original?.column || edge?.source_col || 0
  const from = gap.from || edge?.from || original?.symbol || ''
  const to = gap.to || edge?.to || original?.node_id || gap.breakpoint_node_id || ''
  const originalIdentity = original && (original.file_path || original.node_id || original.symbol || original.line)
  const identity = originalIdentity
    ? JSON.stringify([original.code, original.file_path || '', original.symbol || '', original.node_id || '', original.line || 0, original.column || 0])
    : JSON.stringify([gap.code, file, line, column, from, to, gap.breakpoint_node_id || '', edge?.kind || '', file || from || to ? '' : gap.id])
  return { identity, file, line, column, from: compactEndpoint(from), to: compactEndpoint(to) }
}

// addDiagnostic deduplicates original occurrences within one rule, type, stage, scope and nature.
function addDiagnostic(rule: RuleDiagnostics, input: { code: string; stage: StageKey; kind: DiagnosticKind; gap?: FlowGapEvidence }) {
  const scope: MessageKey = input.gap?.scope === 'root' ? 'flowGapScopeRoot' : input.gap?.scope === 'pair' ? 'flowGapScopePair' : 'flowGapScopeQuery'
  const key = JSON.stringify([input.code, input.stage, scope, input.kind])
  let group = rule.groups.find((entry) => entry.key === key)
  if (!group) {
    group = { key, label: labels[input.code] || 'scanDiagnosticOtherLimit', stage: input.stage, scope, kind: input.kind, occurrences: [] }
    rule.groups.push(group)
  }
  const entry = occurrence(input.gap || { id: '', code: input.code })
  if (!group.occurrences.some((prior) => prior.identity === entry.identity)) group.occurrences.push(entry)
}

// addFlow retains stage ownership while merging duplicate codes and structured gap evidence.
function addFlow(rule: RuleDiagnostics, flow: NativeFlowDiagnostic | null | undefined, stage: StageKey) {
  if (!flow) return
  const detailed = new Set((flow.gaps || []).map((gap) => gap.code))
  for (const code of new Set(flow.truncation_reasons || [])) {
    if (!detailed.has(code)) addDiagnostic(rule, { code, stage, kind: Kind.Budget })
  }
  if (flow.truncated && !flow.truncation_reasons?.length && !flow.gaps?.some((gap) => gap.truncated || gap.nature === DiagnosticNatures.Budget)) {
    addDiagnostic(rule, { code: 'truncated', stage, kind: Kind.Budget })
  }
  for (const gap of flow.gaps || []) {
    const kind = gap.truncated || gap.nature === DiagnosticNatures.Budget ? Kind.Budget
      : gap.nature === DiagnosticNatures.Filtered || gap.code === FlowPairStates.NoPath ? Kind.Normal : Kind.Missing
    addDiagnostic(rule, { code: gap.code, stage, kind, gap })
  }
  if (flow.coverage_limited && !flow.gaps?.some((gap) => gap.nature !== DiagnosticNatures.Filtered && gap.code !== FlowPairStates.NoPath)) {
    addDiagnostic(rule, { code: 'coverage_limited', stage, kind: Kind.Missing })
  }
  for (const pair of flow.pairs || []) {
    if (pair.state === 'found') continue
    const kind = pair.state === FlowPairStates.NoPath ? Kind.Normal : pair.state === FlowPairStates.Failed ? Kind.Failed : Kind.Missing
    const gap: FlowGapEvidence = { id: '', code: pair.state, scope: 'pair', from: pair.source_id, to: pair.target_id }
    addDiagnostic(rule, { code: pair.state, stage, kind, gap })
  }
}

// addExecution labels pair and neighborhood evidence without exposing code-query indexes.
function addExecution(rule: RuleDiagnostics, execution: NativeExecutionDiagnostic | null | undefined, stages: [StageKey, StageKey]) {
  addFlow(rule, execution?.pair, stages[0])
  addFlow(rule, execution?.neighborhood, stages[1])
}

// buildSecurityDiagnostics creates a presentation-only model; original reports stay untouched for export.
export function buildSecurityDiagnostics(items: IncompleteAnalysis[]): RuleDiagnostics[] {
  const rules = new Map<string, RuleDiagnostics>()
  for (const item of items) {
    const key = JSON.stringify([item.rule_id || item.rule_name || '', item.rule_id || item.rule_name ? '' : item.engine])
    const rule: RuleDiagnostics = rules.get(key) || { key, id: item.rule_id, name: item.rule_name, groups: [], statistics: [] }
    if (!rule.name && item.rule_name) rule.name = item.rule_name
    rules.set(key, rule)
    const native = item.evidence
    const discovery = native?.discovery
    if (discovery) {
      const statistic = { stage: Stage.Discovery, nodes: discovery.scanned_nodes || 0, edges: discovery.scanned_edges || 0 }
      if (!rule.statistics.some((entry) => JSON.stringify(entry) === JSON.stringify(statistic))) rule.statistics.push(statistic)
      addFlow(rule, { truncated: discovery.truncated, truncation_reasons: discovery.reasons }, Stage.Discovery)
    }
    addExecution(rule, native?.node, [Stage.NodePair, Stage.NodeNeighborhood])
    for (const flow of native?.code?.flows || []) addExecution(rule, flow, [Stage.CodePair, Stage.CodeNeighborhood])
    const graph = native?.evidence
    if (graph || native?.pairs) {
      addFlow(rule, { truncated: graph?.truncation?.truncated, truncation_reasons: graph?.truncation?.reasons, gaps: graph?.gaps, pairs: native?.pairs }, Stage.Graph)
      for (const code of new Set(graph?.degraded_reasons || [])) {
        if (!graph?.gaps?.some((gap) => gap.code === code)) addDiagnostic(rule, { code, stage: Stage.Graph, kind: Kind.Missing })
      }
    }
    for (const status of graph?.upgrade_statuses || []) {
      const kind = status.state === 'upgraded' || status.state === 'already_attempted' ? Kind.Normal
        : status.state === 'budget_exhausted' ? Kind.Budget : status.state === 'upgrade_failed' ? Kind.Failed : Kind.Missing
      addDiagnostic(rule, { code: status.state, stage: Stage.Graph, kind, gap: { id: status.candidate_key, code: status.state } })
    }
    // An unstructured failure still needs one translated entry, without rendering its raw message.
    if (!rule.groups.length) {
      addDiagnostic(rule, { code: item.code, stage: Stage.Other, kind: Kind.Missing })
    }
  }
  return [...rules.values()]
}
