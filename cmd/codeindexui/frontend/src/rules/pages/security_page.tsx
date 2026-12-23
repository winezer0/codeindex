import { Fragment, useEffect, useMemo, useState } from 'react'
import { Copy, Filter, ShieldAlert } from 'lucide-react'

import { loadSecurityRules, runSecurityScan } from '../api'
import { copyText } from '../clipboard'
import { Badge, CheckboxFilter, EmptyState, ErrorBanner, Loading, Metric, Modal, Pagination, type CheckboxFilterSubfilter, useDismissibleDetails } from '../components'
import { EdgeConfidence } from '../edge_confidence'
import { FlowPathList } from '../flow_path_results'
import { EdgeOrigins } from '../graph_contract'
import { GraphDetailsPanel } from '../graph_details'
import type { AuditGraphPathNode, FlowPath } from '../features/flow/types'
import type { AuditReport, Candidate, Evidence, PathRetention, SecurityRule } from '../features/audit/types'
import type { GraphEdge, GraphNode } from '../features/graph/types'
import type { ResolutionState } from '../graph_contract'
import type { Status } from '../features/workspace/types'
import { candidateSeverity, candidateType, formatNumber, nodeLabel } from '../utils'
import { useI18n } from '../i18n'
import { ResizableDetailLayout } from '../resizable_detail_layout'
import { serializeRuleFile } from '../rule_serialization'
import { SecurityDiagnosticsDialog } from './security_diagnostics_dialog'
import { SecurityExportDialog } from './security_export_dialog'

const severityOptions = ['critical', 'high', 'medium', 'low', 'info']
const ruleTypeOptions = ['call/NODE', 'call/CODE', 'taint/NODE', 'taint/CODE', 'direct/CODE']
const EMPTY_CANDIDATES: Candidate[] = []
const pathRetentionOptions: PathRetention[] = ['semantic_dedup', 'highest_confidence', 'covered_path_dedup', 'node_edge_dedup']
const defaultPathRetention: PathRetention = 'covered_path_dedup'

export function SecurityPage({ status, onReport, initialRuleID = '', onManageRules }: { status: Status; onReport: (report: AuditReport) => void; initialRuleID?: string; onManageRules?: () => void }) {
  const { t, labelSeverity } = useI18n()
  const retentionFilterRef = useDismissibleDetails()
  const [search, setSearch] = useState('')
  const [severities, setSeverities] = useState<string[]>([])
  const [rules, setRules] = useState<SecurityRule[]>([])
  const [selectedRules, setSelectedRules] = useState<string[]>([])
  const [selectionTouched, setSelectionTouched] = useState(false)
  const [selectedRuleModes, setSelectedRuleModes] = useState<string[]>([])
  const [selectedRuleLocates, setSelectedRuleLocates] = useState<string[]>([])
  const [selectedRuleLanguages, setSelectedRuleLanguages] = useState<string[]>([])
  const [pathRetention, setPathRetention] = useState<PathRetention>(defaultPathRetention)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [partialFailure, setPartialFailure] = useState<{ report: AuditReport; message: string }>()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const [selectedNode, setSelectedNode] = useState<GraphNode>()
  const [selectedEdge, setSelectedEdge] = useState<GraphEdge>()
  const [selectedEvidence, setSelectedEvidence] = useState<Evidence>()
  const [detailRuleName, setDetailRuleName] = useState('')
  const [ruleDisplayFormat, setRuleDisplayFormat] = useState<RuleDisplayFormat>('json')
  const [copiedResultID, setCopiedResultID] = useState('')
  const report = status.report
  const filteredRules = useMemo(() => rules.filter((rule) => matchesRuleMetadata(rule, selectedRuleModes, selectedRuleLocates, selectedRuleLanguages)), [rules, selectedRuleLanguages, selectedRuleLocates, selectedRuleModes])
  const ruleNames = useMemo(() => filteredRules.filter((rule) => !rule.disabled).map((rule) => rule.id || ''), [filteredRules])
  const ruleDetails = useMemo(() => new Map([...rules, ...(report?.rules || [])].map((rule) => [rule.id || '', rule])), [report?.rules, rules])
  const ruleLabels = useMemo(() => new Map(rules.map((rule) => [rule.id || '', formatRuleLabel(rule)])), [rules])
  const ruleModes = useMemo(() => uniqueRuleValues(rules.map((rule) => rule.match)), [rules])
  const ruleLocates = useMemo(() => uniqueRuleValues(rules.map((rule) => rule.locate || '')), [rules])
  const ruleLanguages = useMemo(() => uniqueRuleValues(rules.flatMap((rule) => rule.languages || [])), [rules])
  const ruleSeverityPresets = useMemo(() => severityOptions.slice(0, 4).map((severity) => {
    const values = filteredRules.filter((rule) => rule.severity.toLowerCase() === severity).map((rule) => rule.id || '')
    return { label: `${labelSeverity(severity)} (${values.length})`, values }
  }), [filteredRules, labelSeverity])
  const ruleSubfilters = useMemo<CheckboxFilterSubfilter[]>(() => [
    { label: t('ruleMode'), options: ruleModes, selected: selectedRuleModes, onChange: setSelectedRuleModes },
    { label: t('ruleLocate'), options: ruleLocates, selected: selectedRuleLocates, onChange: setSelectedRuleLocates },
    { label: t('ruleLanguage'), options: ruleLanguages, selected: selectedRuleLanguages, onChange: setSelectedRuleLanguages },
  ], [ruleLanguages, ruleLocates, ruleModes, selectedRuleLanguages, selectedRuleLocates, selectedRuleModes, t])
  const rulePresets = ruleSeverityPresets
  const detailRule = useMemo(() => ruleDetails.get(detailRuleName), [detailRuleName, ruleDetails])
  const candidates = report?.candidates?.candidates || EMPTY_CANDIDATES
  const [ruleTypes, setRuleTypes] = useState<string[]>([])
  const [candidateStatuses, setCandidateStatuses] = useState<string[]>([])
  const [queryShapes, setQueryShapes] = useState<string[]>([])
  const statusOptions = useMemo(() => uniqueRuleValues(candidates.map((candidate) => candidate.status)), [candidates])
  const queryShapeOptions = useMemo(() => uniqueRuleValues(candidates.map((candidate) => candidate.query_shape || '')), [candidates])
  const filtered = useMemo(() => filterCandidates(candidates, search, severities, ruleTypes, candidateStatuses, queryShapes), [candidateStatuses, candidates, queryShapes, search, severities, ruleTypes])
  const counts = useMemo(() => countSeverities(candidates), [candidates])
  const auditCounts = useMemo(() => countAuditStates(candidates), [candidates])
  const ruleTypeCounts = useMemo(() => countRuleTypes(candidates), [candidates])
  const [expandedPathIDs, setExpandedPathIDs] = useState<Set<string>>(new Set())
  const filteredPathIDs = useMemo(() => filtered.filter((item) => candidatePaths(item).length > 0 || ruleMatchEvidence(item).length > 0).map((item) => item.id), [filtered])
  const allPathsExpanded = filteredPathIDs.length > 0 && filteredPathIDs.every((id) => expandedPathIDs.has(id))
  useEffect(() => setPage(1), [candidateStatuses, candidates, queryShapes, search, severities, ruleTypes])
  useEffect(() => setExpandedPathIDs(new Set()), [filtered])
  useEffect(() => {
    if (!status.ready) return
    const controller = new AbortController()
    loadSecurityRules(controller.signal).then((result) => setRules(result.rules || [])).catch((cause) => {
      if (!controller.signal.aborted) setError((cause as Error).message)
    })
    return () => controller.abort()
  }, [status.ready])
  useEffect(() => {
    if (!initialRuleID) return
    const selected = rules.find((item) => item.id === initialRuleID && !item.disabled)
    if (selected) { setSelectedRules([selected.id || '']); setSelectionTouched(true) }
  }, [initialRuleID, rules])
  const scan = async () => {
    setLoading(true)
    setError('')
    try {
      const result = await runSecurityScan(selectionTouched ? selectedRules : undefined, pathRetention)
      onReport(result.report)
      setPartialFailure({ report: result.report, message: result.partial_error || '' })
    } catch (cause) {
      setError((cause as Error).message)
    } finally {
      setLoading(false)
    }
  }
  const selectPathNode = (node: GraphNode) => {
    if (node.ruleMatch) {
      setSelectedEvidence(node.ruleMatch)
      setSelectedNode(undefined)
      setSelectedEdge(undefined)
      return
    }
    setSelectedEvidence(undefined)
    setSelectedNode(node)
    setSelectedEdge(undefined)
  }
  const selectPathEdge = (edge: GraphEdge) => {
    setSelectedEvidence(undefined)
    setSelectedEdge(edge)
    setSelectedNode(undefined)
  }
  const copyResult = async (candidate: Candidate) => {
    try {
      await copyText(JSON.stringify(candidate, null, 2))
      setCopiedResultID(candidate.id)
      window.setTimeout(() => setCopiedResultID((current) => current === candidate.id ? '' : current), 1800)
    } catch {
      setError(t('copyFailed'))
    }
  }
  const toggleAllPaths = () => setExpandedPathIDs(allPathsExpanded ? new Set() : new Set(filteredPathIDs))

  if (!status.ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('securityAudit').toLowerCase() })} />

  return <section className="page page-shell security-page graph-subpage">
    <div className="page-heading page-header"><div><h1>{t('securityAudit')}</h1><p>{report?.summary || t('scanResultsHint')}</p></div><div className="security-run-actions">
      <SecurityDiagnosticsDialog items={report?.incomplete_analyses} rules={report?.rules || rules} message={partialFailure?.report === report ? partialFailure?.message : ''} />
      {onManageRules && <button type="button" className="security-manage-rules" onClick={onManageRules}>{t('ruleManagement')}</button>}
      <CheckboxFilter className="security-rule-filter" label={t('ruleFilter')} options={ruleNames} selected={selectedRules} labelFor={(name) => ruleLabels.get(name) || name} onChange={(values) => { setSelectedRules(values); setSelectionTouched(true) }} presets={rulePresets} subfilters={ruleSubfilters} defaultValues={[]} /><details ref={retentionFilterRef} className="graph-filter security-retention-filter"><summary>{t('deduplication')}({pathRetentionShortLabel(pathRetention, t)})</summary><div className="graph-filter-menu">{pathRetentionOptions.map((value) => <label key={value}><input type="radio" name="path-retention" value={value} checked={pathRetention === value} onChange={() => setPathRetention(value)} /><span>{pathRetentionLabel(value, t)}</span></label>)}</div></details><button className="primary" onClick={() => void scan()} disabled={loading}><ShieldAlert size={16} />{loading ? t('scanning') : t('runScan')}</button><SecurityExportDialog report={report} projectRoot={status.root} includeTestFiles={status.include_test_files} /></div></div>
    <ErrorBanner message={error} />
    {loading && <Loading label={t('runningSecurityRules')} />}
    <div className="metrics security-metrics"><Metric label={t('critical')} value={counts.critical} tone="danger" /><Metric label={t('high')} value={counts.high} tone="warning" /><Metric label={t('medium')} value={counts.medium} tone="info" /><Metric label={t('low')} value={counts.low} /><Metric label={t('totalFindings')} value={candidates.length} /><Metric label={t('detectedFindings')} value={auditCounts.detected} /><Metric label={t('supportedFindings')} value={auditCounts.supported} /><Metric label={t('sinkOnlyFindings')} value={auditCounts.sink_only} /><Metric label={t('sourceOnlyFindings')} value={auditCounts.source_only} /></div>
    {!report ? <ResizableDetailLayout className="graph-info-layout" main={<div className="security-results-panel"><EmptyState title={t('noScanResults')} detail={t('scanResultsHint')} /></div>} detail={<GraphDetailsPanel />} /> : <>
      <div className="page-toolbar security-toolbar"><label className="search-field"><Filter size={16} /><input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t('filterResults')} /></label><CheckboxFilter label={t('severity')} options={severityOptions} selected={severities} labelFor={(value) => `${labelSeverity(value)} (${counts[value] || 0})`} defaultValues={[]} onChange={(values) => { setSeverities(values); setPage(1) }} /><CheckboxFilter label={t('ruleType')} options={ruleTypeOptions} selected={ruleTypes} labelFor={(value) => `${value} (${ruleTypeCounts[value] || 0})`} defaultValues={[]} onChange={(values) => { setRuleTypes(values); setPage(1) }} /><CheckboxFilter label={t('status')} options={statusOptions} selected={candidateStatuses} defaultValues={[]} onChange={(values) => { setCandidateStatuses(values); setPage(1) }} /><CheckboxFilter label={t('queryShape')} options={queryShapeOptions} selected={queryShapes} labelFor={(value) => queryShapeLabel(value, t)} defaultValues={[]} onChange={(values) => { setQueryShapes(values); setPage(1) }} /><button type="button" className="security-path-toggle" aria-pressed={allPathsExpanded} disabled={filteredPathIDs.length === 0} onClick={toggleAllPaths}>{allPathsExpanded ? t('collapsePaths') : t('expandPaths')}</button><span>{t('shown', { count: formatNumber(filtered.length) })}</span></div>
      <ResizableDetailLayout className="graph-info-layout security-details-layout" main={<div className="security-results-panel">
      <DataPaths candidates={filtered.slice((page - 1) * pageSize, page * pageSize)} ruleDetails={ruleDetails} copiedResultID={copiedResultID} expanded={expandedPathIDs} onExpandedChange={setExpandedPathIDs} onSelectNode={selectPathNode} onSelectEdge={selectPathEdge} onSelectRule={setDetailRuleName} onCopy={copyResult} />
      <Pagination page={page} pageSize={pageSize} total={filtered.length} totalPages={Math.max(1, Math.ceil(filtered.length / pageSize))} onPageChange={setPage} onPageSizeChange={(value) => { setPageSize(value); setPage(1) }} />
      </div>} detail={<GraphDetailsPanel node={selectedNode} edge={selectedEdge} evidence={selectedEvidence} />} />
    </>}
    <Modal open={Boolean(detailRule)} title={detailRule ? `${detailRule.name} (${securityRuleType(detailRule)})` : ''} onClose={() => setDetailRuleName('')} headerActions={<div className="security-rule-format-switch" role="group" aria-label={t('ruleDisplayFormat')}><button type="button" className={ruleDisplayFormat === 'json' ? 'active' : ''} aria-pressed={ruleDisplayFormat === 'json'} onClick={() => setRuleDisplayFormat('json')}>JSON</button><button type="button" className={ruleDisplayFormat === 'yaml' ? 'active' : ''} aria-pressed={ruleDisplayFormat === 'yaml'} onClick={() => setRuleDisplayFormat('yaml')}>YAML</button></div>}>
      {detailRule && <RuleDetails rule={detailRule} format={ruleDisplayFormat} />}
    </Modal>
  </section>
}

type RuleDisplayFormat = 'json' | 'yaml'

function RuleDetails({ rule, format }: { rule: SecurityRule; format: RuleDisplayFormat }) {
  const rendered = serializeRuleFile(rule, format)
  return <div className="security-rule-details"><pre>{rendered}</pre></div>
}

function DataPaths({ candidates, ruleDetails, copiedResultID, expanded, onExpandedChange, onSelectNode, onSelectEdge, onSelectRule, onCopy }: { candidates: Candidate[]; ruleDetails: Map<string, SecurityRule>; copiedResultID: string; expanded: Set<string>; onExpandedChange: (value: Set<string>) => void; onSelectNode: (node: GraphNode) => void; onSelectEdge: (edge: GraphEdge) => void; onSelectRule: (name: string) => void; onCopy: (candidate: Candidate) => void }) {
  const { t, labelSeverity } = useI18n()
  if (candidates.length === 0) return <EmptyState title={t('noDataPaths')} detail={t('noDataPathsHint')} />
  return <div className="table-wrap security-results-table-wrap"><table className="security-results-table">
    <thead><tr>
      <th>{t('hazardLevel')}</th>
      <th>{t('vulnerabilityType')}</th>
      <th>{t('ruleName')}</th>
      <th>{t('ruleType')}</th>
      <th>{t('status')}</th>
      <th>{t('queryShape')}</th>
      <th>{t('location')}</th>
      <th>{t('vulnerabilityFlow')}</th>
      <th>{t('path')}</th>
      <th>{t('pathConfidence')}</th>
      <th>{t('actions')}</th>
    </tr></thead>
    <tbody>{candidates.map((item) => {
      const paths = candidatePathsWithRuleMatches(item)
      const primaryPath = paths[0]
      const isExpanded = expanded.has(item.id)
      const ruleName = item.rule_name || candidateRuleName(item)
      const ruleID = item.rule_id || ''
      return <Fragment key={item.id}>
        <tr className={`security-result-row${isExpanded ? ' expanded' : ''}`} tabIndex={0} aria-expanded={paths.length > 0 ? isExpanded : undefined} onClick={(event) => { if (paths.length > 0 && !isInteractiveTarget(event.target)) togglePath(expanded, onExpandedChange, item.id) }} onKeyDown={(event) => { if (paths.length === 0 || isInteractiveTarget(event.target)) return; if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); togglePath(expanded, onExpandedChange, item.id) } }}>
          <td><Badge tone={candidateSeverity(item)}>{labelSeverity(candidateSeverity(item))}</Badge></td>
          <td><Badge>{candidateType(item) || t('unknown')}</Badge></td>
          <td><div className="security-table-rule">{ruleDetails.has(ruleID) ? <button type="button" className="security-rule-link" title={t('viewRuleContent')} onClick={(event) => { event.stopPropagation(); onSelectRule(ruleID) }}>{ruleName}</button> : <strong>{ruleName}</strong>}</div></td>
          <td><Badge>{candidateRuleType(item) || t('unknown')}</Badge></td>
          <td><Badge>{item.status || t('unknown')}</Badge></td>
          <td><Badge>{queryShapeLabel(item.query_shape, t)}</Badge></td>
          <td className="mono security-table-location">{formatCandidateLocation(item, t('unknownLocation'))}</td>
          <td><Badge tone="relation">{vulnerabilityFlowLabel(item, t)}</Badge></td>
          <td><div className="security-table-path"><strong>{primaryPath ? pathSummary(primaryPath) : t('noDataPaths')}</strong></div></td>
          <td><EdgeConfidence confidence={primaryPath?.confidence} state={primaryPath?.state} /></td>
          <td><div className="security-result-actions"><button type="button" className="security-copy-button" title={t('copyResultJson')} aria-label={t('copyResultJson')} onClick={(event) => { event.stopPropagation(); onCopy(item) }}><Copy size={14} /><span>{copiedResultID === item.id ? t('copied') : t('copy')}</span></button></div></td>
        </tr>
        {isExpanded && paths.length > 0 && <tr className="security-result-detail"><td colSpan={11}><FlowPathList title={t('vulnerabilityPaths')} flowType={t('vulnerabilityFlow')} paths={paths} onSelect={onSelectNode} onSelectEdge={onSelectEdge} showCount={false} /></td></tr>}
      </Fragment>
    })}</tbody>
  </table></div>
}

function togglePath(expanded: Set<string>, setExpanded: (value: Set<string>) => void, id: string): void {
  const next = new Set(expanded)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  setExpanded(next)
}

function isInteractiveTarget(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && Boolean(target.closest('button, a, input, select, textarea'))
}

function ruleMatchEvidence(candidate: Candidate): Evidence[] {
  return (candidate.evidence || []).filter((item) => item.role === 'rule_match' || item.type === 'rule_match')
}

function candidatePathsWithRuleMatches(candidate: Candidate): FlowPath[] {
  const paths = candidatePaths(candidate)
  const matches = ruleMatchEvidence(candidate)
  if (matches.length === 0) return paths
  const linked = new Set<number>()
  const result = paths.map((path) => {
    const pathMatches = matches.filter((match, index) => {
      const belongsToPath = match.path_id ? match.path_id === path.id : paths.length === 1
      if (belongsToPath) linked.add(index)
      return belongsToPath
    })
    return pathMatches.length > 0 && isCodeFlowCandidate(candidate) ? appendRuleMatchNodes(path, pathMatches) : path
  })
  matches.forEach((match, index) => {
    if (linked.has(index)) return
    result.push({
      id: match.path_id || `rule-match-${index}`,
      nodes: [ruleMatchNode(match, match.path_id, index)], edges: [], direction: 'security',
      confidence: candidate.confidence?.numeric,
    })
  })
  return result
}

function isCodeFlowCandidate(candidate: Candidate): boolean {
  return candidate.locate?.toUpperCase() === 'CODE'
}

function appendRuleMatchNodes(path: FlowPath, matches: Evidence[]): FlowPath {
  const nodes = [...path.nodes]
  const edges = [...path.edges]
  matches.forEach((match, index) => {
    const node = ruleMatchNode(match, path.id, index)
    const previous = nodes[nodes.length - 1]
    if (previous) {
      edges.push({
        from: previous.id, to: node.id, kind: EdgeOrigins.TextMatched,
        file_path: match.location?.file_path, line: match.location?.line_start,
        origin: EdgeOrigins.TextMatched, confidence: 1, confidence_source: 'deterministic-rule', state: 'resolved',
      })
    }
    nodes.push(node)
  })
  return { ...path, nodes, edges }
}

function ruleMatchNode(evidence: Evidence, pathID: string | undefined, index: number): GraphNode {
  return {
    id: `rule-match:${pathID || 'standalone'}:${index}`,
    name: evidence.matched_text || evidence.snippet || evidence.location?.symbol || evidence.type || 'rule match',
    kind: 'rule_match', file_path: evidence.location?.file_path || '',
    start_line: evidence.location?.line_start || 0, end_line: evidence.location?.line_end,
    language: '', view_only: true, ruleMatch: evidence,
  }
}

function candidateRuleName(candidate: Candidate): string {
  return candidate.rule_name || candidate.class_id || candidate.id
}

function formatCandidateLocation(candidate: Candidate, unknown: string): string {
  const location = candidate.location
  if (!location.file_path) return unknown
  const line = location.line_start > 0 ? `${location.line_start}${location.line_end > location.line_start ? `-${location.line_end}` : ''}` : unknown
  return `${location.file_path}:${line}${location.symbol ? ` · ${location.symbol}` : ''}`
}

function pathSummary(path: FlowPath): string {
  const labels = path.nodes.map(nodeLabel)
  if (labels.length <= 3) return labels.join(' → ')
  return `${labels.slice(0, 3).join(' → ')} → +${labels.length - 3}`
}

function vulnerabilityFlowLabel(candidate: Candidate, t: (key: 'flowCall' | 'flowData' | 'flowText' | 'unknown') => string): string {
  switch (candidate.rule_type?.split('/')[0].toUpperCase()) {
  case 'CALL': return t('flowCall')
  case 'TAINT': return t('flowData')
  case 'DIRECT': return t('flowText')
  default: return t('unknown')
  }
}

function candidatePaths(candidate: Candidate): FlowPath[] {
  return (candidate.evidence || []).map(pathFromEvidence).filter((path): path is FlowPath => path !== undefined)
}

function pathFromEvidence(evidence: Evidence): FlowPath | undefined {
  const path = evidence.graph_path
  if (!path || path.node_ids.length === 0) return undefined
  const nodes = path.node_ids.map((id) => pathNode(id, evidence.graph_nodes?.[id]))
  const state = resolutionState(path.state)
  const edges = (path.edges || []).slice(0, Math.max(0, nodes.length - 1)).map((edge) => ({
    from: edge.from,
    to: edge.to,
    kind: edge.kind,
    file_path: edge.source_file,
    line: edge.line,
    origin: edge.origin,
    vias: edge.vias,
    confidence: edge.confidence,
    confidence_source: edge.confidence_source,
    state: resolutionState(edge.resolution_state) || state,
  }))
  return { id: path.id, nodes, edges, direction: 'security', confidence: path.confidence, confidence_source: path.confidence_source, state }
}

function pathNode(id: string, info?: AuditGraphPathNode): GraphNode {
  return {
    id,
    name: info?.name || id,
    qual_name: info?.qual_name,
    package: info?.package,
    kind: info?.kind || 'unknown',
    file_path: info?.file_path || '',
    start_line: info?.start_line || 0,
    end_line: info?.end_line,
    language: info?.language || '',
  }
}

function resolutionState(value?: string): ResolutionState | undefined {
  return value === 'resolved' || value === 'potential' || value === 'unresolved' ? value : undefined
}

export function filterCandidates(values: Candidate[], search: string, severity: string | string[], ruleTypes: string[] = [], statuses: string[] = [], queryShapes: string[] = []): Candidate[] {
  const needle = search.toLowerCase()
  const selectedSeverities = Array.isArray(severity) ? severity : severity ? [severity] : []
  return values.filter((item) => {
    if (selectedSeverities.length > 0 && !selectedSeverities.includes(candidateSeverity(item))) return false
    if (ruleTypes.length > 0 && !ruleTypes.includes(candidateRuleType(item))) return false
    if (statuses.length > 0 && !statuses.includes(item.status)) return false
    if (queryShapes.length > 0 && !queryShapes.includes(item.query_shape || '')) return false
    const evidence = (item.evidence || []).map((value) => `${value.role} ${value.type} ${value.pattern || ''} ${value.matched_text || ''} ${value.summary || ''} ${value.snippet || ''} ${value.location?.symbol || ''} ${value.location?.file_path || ''}`).join(' ')
    return `${candidateType(item)} ${candidateRuleType(item)} ${item.status} ${item.query_shape || ''} ${item.call_path || ''} ${item.data_flow || ''} ${item.location.file_path} ${item.location.symbol || ''} ${item.repair || ''} ${evidence}`.toLowerCase().includes(needle)
  })
}

export function candidateRuleType(candidate: Candidate): string {
  return formatRuleType(candidate.rule_type, candidate.locate)
}

function normalizeRuleMode(value?: string): string {
  const mode = value?.trim().toLowerCase()
  return mode || ''
}

function normalizeLocate(value?: string): string {
  const locate = value?.trim().toUpperCase()
  return locate || ''
}

function formatRuleType(modeValue?: string, locateValue?: string): string {
  const mode = normalizeRuleMode(modeValue)
  const locate = normalizeLocate(locateValue)
  return mode && locate ? `${mode}/${locate}` : ''
}

export function countSeverities(values: Candidate[]): Record<string, number> {
  return values.reduce<Record<string, number>>((result, item) => { const name = candidateSeverity(item); result[name] = (result[name] || 0) + 1; return result }, { critical: 0, high: 0, medium: 0, low: 0, info: 0 })
}

export function countRuleTypes(values: Candidate[]): Record<string, number> {
  return values.reduce<Record<string, number>>((result, item) => {
    const type = candidateRuleType(item)
    if (type) result[type] = (result[type] || 0) + 1
    return result
  }, Object.fromEntries(ruleTypeOptions.map((type) => [type, 0])))
}

export function countAuditStates(values: Candidate[]): Record<string, number> {
  return values.reduce<Record<string, number>>((result, item) => {
    result[item.status] = (result[item.status] || 0) + 1
    if (item.query_shape) result[item.query_shape] = (result[item.query_shape] || 0) + 1
    return result
  }, { detected: 0, supported: 0, sink_only: 0, source_only: 0 })
}

function queryShapeLabel(value: string | undefined, t: (key: 'queryPair' | 'querySinkOnly' | 'querySourceOnly' | 'unknown') => string): string {
  switch (value) {
  case 'pair': return t('queryPair')
  case 'sink_only': return t('querySinkOnly')
  case 'source_only': return t('querySourceOnly')
  default: return value || t('unknown')
  }
}

function formatRuleLabel(rule: SecurityRule): string {
  const details = [securityRuleType(rule), rule.category, rule.severity].filter(Boolean).join(' · ')
  const label = rule.id ? `${rule.name} [${rule.id}]` : rule.name
  return details ? `${label} (${details})` : label
}

function uniqueRuleValues(values: string[]): string[] {
  const unique = new Map<string, string>()
  values.forEach((value) => {
    const normalized = value.trim()
    if (normalized && !unique.has(normalized.toLowerCase())) unique.set(normalized.toLowerCase(), normalized)
  })
  return Array.from(unique.values()).sort((left, right) => left.localeCompare(right, undefined, { sensitivity: 'base' }))
}

function matchesRuleMetadata(rule: SecurityRule, modes: string[], locates: string[], languages: string[]): boolean {
  const matches = (value: string, selected: string[]) => selected.length === 0 || selected.some((item) => item.toLowerCase() === value.toLowerCase())
  const ruleLanguages = (rule.languages || []).map((value) => value.trim()).filter(Boolean)
  return matches(rule.match.trim(), modes) && matches((rule.locate || '').trim(), locates) && (languages.length === 0 || ruleLanguages.some((value) => matches(value, languages)))
}

function pathRetentionLabel(value: PathRetention, translate: (key: 'deduplicationSemanticDedup' | 'deduplicationHighestConfidence' | 'deduplicationCoveredPathDedup' | 'deduplicationNodeEdgeDedup') => string): string {
  if (value === 'node_edge_dedup') return translate('deduplicationNodeEdgeDedup')
  if (value === 'highest_confidence') return translate('deduplicationHighestConfidence')
  if (value === 'covered_path_dedup') return translate('deduplicationCoveredPathDedup')
  return translate('deduplicationSemanticDedup')
}

function pathRetentionShortLabel(value: PathRetention, translate: (key: 'deduplicationSemanticDedupShort' | 'deduplicationHighestConfidenceShort' | 'deduplicationCoveredPathDedupShort' | 'deduplicationNodeEdgeDedupShort') => string): string {
  if (value === 'node_edge_dedup') return translate('deduplicationNodeEdgeDedupShort')
  if (value === 'highest_confidence') return translate('deduplicationHighestConfidenceShort')
  if (value === 'covered_path_dedup') return translate('deduplicationCoveredPathDedupShort')
  return translate('deduplicationSemanticDedupShort')
}

function securityRuleType(rule: SecurityRule): string {
  return formatRuleType(rule.match, rule.locate)
}
