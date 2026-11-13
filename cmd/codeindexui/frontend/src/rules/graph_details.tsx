import { useEffect, useState, type ReactNode } from 'react'

import { loadSource, loadSymbol } from './api'
import { Badge, DetailSection, EmptyState, Loading, PropertyLabel } from './components'
import { EdgeConfidence, ResolutionStateBadge } from './edge_confidence'
import { useI18n, type MessageKey } from './i18n'
import { NodeEnumBadge, declarationOriginMessageKeys, formatLocalizedEnum, moduleClassMessageKeys, resolutionStateMessageKeys } from './node_classification'
import { Related } from './flow_source_components'
import type { Evidence } from './features/audit/types'
import type { GraphEdge, GraphNode, SourceResponse, SymbolDetail } from './features/graph/types'
import type { TypeEvidenceCandidate, TypeEvidenceView } from './type_evidence_types'
import { edgeEndpointLabel, nodeLabel } from './utils'

export type GraphDetailsPanelProps = {
  node?: GraphNode
  detail?: SymbolDetail
  edge?: GraphEdge
  evidence?: Evidence
  packageFilter?: string
}

// GraphDetailsPanel displays audit node, edge, and rule-match evidence.
export function GraphDetailsPanel({ node, detail, edge, evidence, packageFilter = '' }: GraphDetailsPanelProps) {
  const [loadedDetail, setLoadedDetail] = useState<SymbolDetail>()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    setLoadedDetail(detail)
    setError('')
    if (detail || !node || node.view_only) {
      setLoading(false)
      return
    }
    setLoading(true)
    const controller = new AbortController()
    loadSymbol(node.id, controller.signal, { includeDataflow: true }, packageFilter).then(setLoadedDetail).catch((cause) => {
      if ((cause as Error).name !== 'AbortError') setError((cause as Error).message)
    }).finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [detail, node, packageFilter])

  if (edge) return <EdgeDetail edge={edge} />
  if (evidence) return <RuleMatchDetail evidence={evidence} />
  return <NodeDetail node={node} detail={detail || loadedDetail} loading={loading} error={error} />
}

function RuleMatchDetail({ evidence }: { evidence: Evidence }) {
  const { t } = useI18n()
  const location = evidence.location?.file_path
    ? `${evidence.location.file_path}:${evidence.location.line_start || t('unknownLocation')}`
    : ''
  return <aside className="node-detail">
    <h2>{evidence.matched_text || evidence.snippet || evidence.location?.symbol || evidence.type || t('ruleMatch')}</h2>
    <div className="badge-row"><Badge tone="relation">{t('ruleMatch')}</Badge></div>
    {evidence.summary && <p>{evidence.summary}</p>}
    <DetailSection title={t('detailBasicInfo')}>
      <dl>
        <Field label={t('pathId')} help={t('helpPathId')} value={evidence.path_id} mono />
        <Field label={t('anchorNode')} help={t('helpAnchorNode')} value={evidence.anchor_node_id} mono />
        <CodeField label={t('rulePattern')} help={t('helpRulePattern')} value={evidence.pattern} />
        <CodeField label={t('matchedText')} help={t('helpMatchedText')} value={evidence.matched_text} />
        <Field label={t('location')} help={t('helpLocation')} value={location} mono />
        <CodeField label={t('evidence')} help={t('helpEvidence')} value={evidence.snippet} />
      </dl>
    </DetailSection>
  </aside>
}

function NodeDetail({ node, detail, loading, error }: { node?: GraphNode; detail?: SymbolDetail; loading: boolean; error: string }) {
  const { t, labelKind } = useI18n()
  const selected = detail?.node || node
  if (!selected) return <aside className="node-detail"><EmptyState title={t('graphDetail')} detail={t('graphDetailHint')} /></aside>
  const code = detail?.code || selected.source_code
  const sourceInfoTitle = `${t('detailSourceInfo')} (${code || (selected.file_path && selected.start_line) ? t('detailAvailable') : t('detailUnavailable')})`
  return <aside className="node-detail">
    <h2>{nodeLabel(selected)}</h2>
    <div className="badge-row"><Badge>{labelKind(selected.kind)}</Badge><Badge>{labelDetailValue(selected.language, t('detailEmpty'), t('detailUnknown'))}</Badge></div>
    <DetailSection title={t('detailBasicInfo')}>
      <dl>
        <Field label={t('id')} help={t('helpId')} value={selected.id} mono />
        <Field label={t('qualifiedName')} help={t('helpQualifiedName')} value={selected.qual_name} mono />
        <Field label={t('file')} help={t('helpFile')} value={selected.file_path} mono />
        <Field label={t('lines')} help={t('helpLines')} value={formatLines(selected)} />
        <Field label={t('columns')} help={t('helpColumns')} value={formatColumns(selected)} />
        <Field label={t('workspace')} help={t('helpWorkspace')} value={selected.workspace_id} mono />
        <Field label={t('repo')} help={t('helpRepo')} value={selected.repo_prefix} mono />
        <Field label={t('project')} help={t('helpProject')} value={selected.project_id} mono />
        <Field label={t('scope')} help={t('helpScope')} value={selected.scope_id} mono />
        <Field label={t('package')} help={t('helpPackage')} value={selected.package} mono />
      </dl>
    </DetailSection>
    <DetailSection title={t('detailCodeUnit')}>
      <dl>
        <Field label={t('codeUnitId')} help={t('helpCodeUnitId')} value={selected.unit_id} mono />
        <Field label={t('codeUnitKind')} help={t('helpCodeUnitKind')} value={selected.unit_kind} />
        <Field label={t('typeName')} help={t('helpTypeName')} value={selected.type_name} />
        <CodeField label={t('signature')} help={t('helpSignature')} value={selected.signature} />
        <Field label={t('visibility')} help={t('helpVisibility')} value={selected.visibility} />
        <CodeField label={t('doc')} help={t('helpDoc')} value={selected.doc} />
      </dl>
    </DetailSection>
    <DetailSection title={t('detailClassificationResolution')}>
      <dl>
        <Field label={t('moduleClass')} help={t('helpModuleClass')} value={<NodeEnumBadge value={selected.module_class} keys={moduleClassMessageKeys} />} />
        <Field label={t('resolutionState')} help={t('helpResolutionState')} value={<NodeEnumBadge value={selected.resolution_state} keys={resolutionStateMessageKeys} />} />
        <Field label={t('declarationOrigin')} help={t('helpDeclarationOrigin')} value={<NodeEnumBadge value={selected.declaration_origin} keys={declarationOriginMessageKeys} />} />
        <Field label={t('ecosystem')} help={t('helpEcosystem')} value={selected.ecosys} />
        <Field label={t('external')} help={t('helpExternal')} value={selected.external === undefined ? undefined : selected.external ? t('yes') : t('no')} />
        <Field label={t('viewOnly')} help={t('helpViewOnly')} value={selected.view_only === undefined ? undefined : selected.view_only ? t('yes') : t('no')} />
      </dl>
      {detail?.errors?.map((item) => <p className="detail-error" key={item}>{item}</p>)}
    </DetailSection>
    <DetailSection title={t('detailCallAccess')}>
      <dl>
        <Field label={t('callBoundaryKind')} help={t('helpCallBoundaryKind')} value={formatEnum(selected.call_boundary_kind, boundaryNames)} />
        <Field label={t('callArgumentCount')} help={t('helpCallArgumentCount')} value={selected.arg_count} />
        <Field label={t('accessScopeState')} help={t('helpAccessScopeState')} value={formatLocalizedString(selected.access_scope_state, accessScopeStateMessageKeys, t)} />
        <JSONField label={t('accessScopes')} help={t('helpAccessScopes')} value={selected.access_scopes} />
      </dl>
    </DetailSection>
    <DetailSection title={t('detailContract')} defaultOpen={false}>
      <dl>
        <Field label={t('contractId')} help={t('helpContractId')} value={selected.contract_id} mono />
        <Field label={t('contractType')} help={t('helpContractType')} value={selected.contract_type} />
        <Field label={t('contractRole')} help={t('helpContractRole')} value={selected.contract_role} />
        <Field label={t('contractSymbol')} help={t('helpContractSymbol')} value={selected.contract_symbol_id} mono />
        <Field label={t('contractOrigin')} help={t('helpContractOrigin')} value={selected.contract_origin} />
        <Field label={t('bindingStatus')} help={t('helpBindingStatus')} value={selected.contract_binding_status} />
        <Field label={t('bindingReason')} help={t('helpBindingReason')} value={selected.contract_binding_reason} />
        <JSONField label={t('contractMetadata')} help={t('helpContractMetadata')} value={selected.contract_meta} />
      </dl>
    </DetailSection>
    <DetailSection title={t('detailMetadata')} defaultOpen={false}>
      <dl><JSONField label={t('nodeMetadata')} help={t('helpNodeMetadata')} value={selected.node_meta} /></dl>
    </DetailSection>
    <TypeEvidence values={detail?.type_evidence || []} />
    <DetailSection title={`${t('detailNodeCallers')} (${detail?.callers?.length || 0})`}>
      <Related title={t('callers')} values={detail?.callers || []} edges={detail?.caller_edges} direction="caller" showKind showHeading={false} />
    </DetailSection>
    <DetailSection title={`${t('detailNodeCallees')} (${detail?.callees?.length || 0})`}>
      <Related title={t('callees')} values={detail?.callees || []} edges={detail?.callee_edges} direction="callee" showKind showHeading={false} />
    </DetailSection>
    <DetailSection title={`${t('detailDataFlow')} (${detail?.dataflow?.length || 0})`}>
      <DataFlow values={detail?.dataflow || []} nodes={detail ? [detail.node, ...detail.callers, ...detail.callees] : [selected]} showHeading={false} />
    </DetailSection>
    <DetailSection title={sourceInfoTitle}>
      {error && <p className="detail-error">{error}</p>}
      {loading && <Loading label={t('loadingSource')} />}
      {code && <><h3>{t('source')}</h3><pre>{code}</pre></>}
      <SourceContext file={selected.file_path} line={selected.start_line} />
    </DetailSection>
  </aside>
}

function TypeEvidence({ values }: { values: TypeEvidenceView[] }) {
  const { t } = useI18n()
  if (!values.length) return null
  return <DetailSection title={t('detailTypeEvidence')}>
    {values.map((view) => <div className="type-evidence-slot" key={`${view.role}:${view.return_position || 0}`}>
      <h3>{view.role}{view.return_position !== undefined ? ` #${view.return_position}` : ''}</h3>
      <p>{t('typeEvidenceEffective')}: {view.result.effective.length ? view.result.effective.map(typeCandidateLabel).join(', ') : t('detailEmpty')}</p>
      {view.result.slots?.length ? <><h4>{t('typeEvidenceSlots')}</h4><div className="table-wrap"><table><thead><tr><th>{t('typeEvidenceRaw')}</th><th>{t('typeEvidenceAnnotation')}</th><th>{t('typeEvidenceShape')}</th><th>{t('typeEvidenceKind')}</th><th>{t('typeEvidenceSource')}</th><th>{t('typeEvidenceReason')}</th></tr></thead>
        <tbody>{view.result.slots.map((slot, index) => <tr key={`${slot.role}:${slot.return_position || 0}:${index}`}><td>{slot.raw || t('detailEmpty')}</td><td>{slot.annotation || t('detailEmpty')}</td><td>{slot.shape || t('detailEmpty')}</td><td>{slot.evidence.level || t('detailEmpty')}</td><td>{slot.evidence.source || t('detailEmpty')}</td><td>{slot.reason || t('detailEmpty')}</td></tr>)}</tbody>
      </table></div></> : null}
      <div className="table-wrap"><table><thead><tr><th>{t('typeEvidenceType')}</th><th>{t('typeEvidenceKind')}</th><th>{t('typeEvidenceSource')}</th><th>{t('typeEvidenceState')}</th><th>{t('typeEvidenceReason')}</th></tr></thead>
        <tbody>{view.result.candidates.map((candidate, index) => <tr key={`${typeCandidateLabel(candidate)}:${index}`}><td>{typeCandidateLabel(candidate)}</td><td>{candidate.evidence.level || t('detailEmpty')}</td><td>{candidate.evidence.source || t('detailEmpty')}</td><td>{candidate.classification.state || t('detailEmpty')}</td><td>{candidate.reason || t('detailEmpty')}</td></tr>)}</tbody>
      </table></div>
      {view.result.used_fallback && <p className="detail-warning">{t('typeEvidenceFallback')}</p>}
      {view.result.conflicts?.map((conflict, index) => <p className="detail-warning" key={index}>{t('typeEvidenceConflict')}: {conflict.canonical_keys.join(', ')}</p>)}
      {view.result.capacity?.filter((item) => item.overflowed).map((item, index) => <p className="detail-warning" key={index}>{t('typeEvidenceOverflow')}: {item.original_count || 0} → {item.retained_count || 0}</p>)}
    </div>)}
  </DetailSection>
}

function typeCandidateLabel(candidate: TypeEvidenceCandidate): string {
  return candidate.target.name || candidate.target.id || candidate.raw || '—'
}

function Field({ label, value, help, mono = false }: { label: string; value: ReactNode; help: string; mono?: boolean }) {
  const { t } = useI18n()
  const display = detailValue(value, t('detailEmpty'), t('detailUnknown'))
  return <><dt><PropertyLabel label={label} help={help} /></dt><dd className={mono ? 'mono' : undefined}>{display}</dd></>
}

function JSONField({ label, value, help }: { label: string; value?: unknown; help: string }) {
  const { t } = useI18n()
  const hasValue = value !== undefined && value !== null && typeof value === 'object' && Object.keys(value).length > 0
  return <><dt><PropertyLabel label={label} help={help} /></dt><dd className="json-field">{hasValue
    ? <pre className="source-code-frame"><code>{JSON.stringify(value, null, 2)}</code></pre>
    : t('detailEmpty')}</dd></>
}

function CodeField({ label, value, help }: { label: string; value?: string; help: string }) {
  const { t } = useI18n()
  const display = detailValue(value, t('detailEmpty'), t('detailUnknown'))
  return <><dt><PropertyLabel label={label} help={help} /></dt><dd className="code-field">{display === value && value
    ? <pre className="source-code-frame"><code>{value}</code></pre>
    : display}</dd></>
}

function formatLines(node: GraphNode): string { return node.start_line ? `${node.start_line}${node.end_line ? `-${node.end_line}` : ''}` : '' }
function formatColumns(node: GraphNode): string { return node.start_col || node.end_col ? `${node.start_col || 0}-${node.end_col || 0}` : '' }
function formatEnum(value: string | number | undefined, names: Record<number, string>): string | number | undefined {
  return typeof value === 'number' && names[value] ? `${value} (${names[value]})` : value
}
function formatLocalizedString(value: string | undefined, keys: Record<string, MessageKey>, t: (key: MessageKey) => string): string | undefined {
  if (typeof value !== 'string') return value
  const key = value.trim().toLowerCase()
  return keys[key] ? t(keys[key]) : value
}
function formatEvidence(value: string | number | undefined): string | undefined {
  if (typeof value !== 'number') return value
  const names = Object.entries(evidenceNames).filter(([bit]) => (value & Number(bit)) !== 0).map(([, name]) => name)
  return names.length ? `${value} (${names.join(', ')})` : String(value)
}
function detailValue(value: ReactNode, empty: string, unknown: string): ReactNode {
  if (value === undefined || value === null) return empty
  if (typeof value === 'string') {
    const normalized = value.trim()
    if (!normalized) return empty
    if (normalized.toLowerCase() === 'unknown') return unknown
  }
  return value
}

function labelDetailValue(value: unknown, empty: string, unknown: string): string {
  return String(detailValue(value as ReactNode, empty, unknown))
}

const accessScopeStateMessageKeys: Record<string, MessageKey> = { unknown: 'accessScopeStateUnknown', parsed: 'accessScopeStateParsed', complete: 'accessScopeStateComplete', incomplete: 'accessScopeStateIncomplete' }
const boundaryNames = { 0: 'code', 1: 'rpc', 2: 'http', 3: 'message', 4: 'database', 5: 'native' }
const targetRelationNames = { 0: 'unknown', 1: 'same_file', 2: 'same_type', 3: 'same_package', 4: 'same_project', 5: 'same_workspace', 6: 'external_module' }
const evidenceNames = { 1: 'lexical_scope', 2: 'receiver_type', 4: 'same_package', 8: 'explicit_import', 16: 'module_binding', 32: 'workspace_index', 64: 'manifest', 128: 'type_inference', 256: 'lsp', 512: 'heuristic' }

// EdgeDetail renders all persisted and query-derived evidence for one edge.
export function EdgeDetail({ edge }: { edge: GraphEdge }) {
  const { t, labelEdge } = useI18n()
  const location = edge.file_path ? `${labelDetailValue(edge.file_path, t('detailEmpty'), t('detailUnknown'))}${edge.line ? `:${edge.line}${edge.source_col !== undefined ? `:${edge.source_col}` : ''}` : ''}` : t('detailEmpty')
  const sourceInfoTitle = `${t('detailSourceInfo')} (${edge.file_path && edge.line && edge.line > 0 ? t('detailAvailable') : t('detailUnavailable')})`
  const candidateNodes = edge.candidate_node_ids?.length ? <ul className="audit-candidate-list">{edge.candidate_node_ids.map((id) => <li key={id} className="mono">{id}</li>)}</ul> : t('none')
  const candidateEvidence = edge.candidate_evidence?.length ? <ul className="audit-candidate-list">{edge.candidate_evidence.map((item, index) => <li key={`${item.candidate_id}-${index}`}><span className="mono">{item.candidate_id}</span> · {item.supports.map((support) => `${support.match_type} · ${support.reason}`).join(' | ')}</li>)}</ul> : t('none')
  const candidateExclusions = edge.candidate_exclusions?.length ? <ul className="audit-candidate-list">{edge.candidate_exclusions.map((item, index) => <li key={`${item.candidate_id}-${index}`}><span className="mono">{item.candidate_id}</span> · {item.reason}{item.detail ? ` · ${item.detail}` : ''}</li>)}</ul> : t('none')
  const resolutionSupports = edge.resolution_supports?.length ? edge.resolution_supports.map((support) => `${support.match_type} · ${support.reason}`).join(' | ') : t('none')
  return <aside className="node-detail edge-detail">
    <h2>{t('edgeDetail')}</h2><div className="badge-row"><Badge tone="relation">{labelEdge(edge.kind)}</Badge><ResolutionStateBadge state={edge.state} /></div>
    <DetailSection title={t('detailRelationOverview')}>
      <dl>
        <Field label={t('from')} help={t('helpFrom')} value={edge.from} mono />
        <Field label={t('to')} help={t('helpTo')} value={edge.to} mono />
        <Field label={t('targetRelation')} help={t('helpTargetRelation')} value={formatEnum(edge.target_relation, targetRelationNames)} />
        <Field label={t('callBoundaryKind')} help={t('helpCallBoundaryKind')} value={formatEnum(edge.call_boundary_kind, boundaryNames)} />
        <Field label={t('crossRepo')} help={t('helpCrossRepo')} value={edge.cross_repo ? t('yes') : t('no')} />
      </dl>
    </DetailSection>
    <DetailSection title={t('detailClassificationResolution')}>
      <dl>
        <Field label={t('confidence')} help={t('helpConfidence')} value={<EdgeConfidence confidence={edge.confidence} state={edge.state} />} />
        <Field label={t('origin')} help={t('helpOrigin')} value={edge.origin} />
        <Field label={t('factOrigin')} help={t('helpFactOrigin')} value={edge.fact_origin} />
        <Field label={t('candidate')} help={t('helpCandidate')} value={edge.candidate ? t('yes') : t('no')} />
        <Field label={t('candidateStatus')} help={t('helpCandidateStatus')} value={edge.candidate_status} />
        <Field label={t('analysisRevision')} help={t('helpAnalysisRevision')} value={edge.analysis_revision} />
        <Field label={t('confidenceSource')} help={t('helpConfidenceSource')} value={edge.confidence_source} />
        <Field label={t('semanticSource')} help={t('helpSemanticSource')} value={edge.semantic_source} />
        <Field label={t('targetModuleClass')} help={t('helpTargetModuleClass')} value={formatLocalizedEnum(edge.target_module_class, moduleClassMessageKeys, t)} />
        <Field label={t('targetResolutionState')} help={t('helpTargetResolutionState')} value={formatLocalizedEnum(edge.target_resolution_state, resolutionStateMessageKeys, t)} />
        <Field label={t('resolutionEvidence')} help={t('helpResolutionEvidence')} value={formatEvidence(edge.resolution_evidence)} />
      </dl>
    </DetailSection>
    <DetailSection title={t('detailCallContext')}>
      <dl>
        <Field label={t('sourceFile')} help={t('helpFile')} value={location} mono />
        <Field label={t('source')} help={t('helpSource')} value={edge.source} />
        <Field label={t('alias')} help={t('helpAlias')} value={edge.alias} />
        <Field label={t('via')} help={t('helpVia')} value={edge.vias?.join(' → ')} mono />
        <Field label={t('resolverReason')} help={t('helpResolverReason')} value={edge.resolver_reason} />
        <Field label={t('traversalDirection')} help={t('helpTraversalDirection')} value={edge.traversal_direction} />
      </dl>
    </DetailSection>
    <DetailSection title={t('detailCandidates')} defaultOpen={false}>
      <dl>
        <Field label={t('candidateNodes')} help={t('helpCandidateNodes')} value={candidateNodes} />
        <Field label={t('candidateEvidence')} help={t('helpCandidateEvidence')} value={candidateEvidence} />
        <Field label={t('candidateExclusions')} help={t('helpCandidateEvidence')} value={candidateExclusions} />
        <Field label={t('resolutionEvidence')} help={t('helpResolutionEvidence')} value={resolutionSupports} />
      </dl>
    </DetailSection>
    <DetailSection title={sourceInfoTitle}>
      <SourceContext file={edge.file_path} line={edge.line} />
    </DetailSection>
  </aside>
}

function SourceContext({ file, line }: { file?: string; line?: number }) {
  const { t } = useI18n()
  const [source, setSource] = useState<SourceResponse>()
  const [error, setError] = useState('')
  useEffect(() => {
    if (!file || !line || line < 1) {
      setSource(undefined)
      return
    }
    const controller = new AbortController()
    setError('')
    loadSource(file, line, 6, controller.signal).then(setSource).catch((cause) => {
      if ((cause as Error).name !== 'AbortError') setError((cause as Error).message)
    })
    return () => controller.abort()
  }, [file, line])
  if (!file || !line || line < 1) return null
  return <section className="source-context"><h3>{t('sourceContext')}</h3>{error ? <p className="detail-error">{error}</p> : !source ? <Loading label={t('loadingSource')} /> : <SourceLines source={source} />}</section>
}

function SourceLines({ source }: { source: SourceResponse }) {
  return <pre className="source-lines">{source.lines.map((item) => <span key={item.number} className={item.target ? 'source-line target' : 'source-line'}><strong>{String(item.number).padStart(5, ' ')}</strong> {item.text}{'\n'}</span>)}</pre>
}

function DataFlow({ values, nodes, showHeading = true }: { values: GraphEdge[]; nodes: GraphNode[]; showHeading?: boolean }) {
  const { t, labelEdge } = useI18n()
  const names = new Map(nodes.map((item) => [item.id, nodeLabel(item)]))
  const endpoint = (id: string) => compactEndpointLabel(names.get(id), id)
  return <div className="related">{showHeading && <h3>{t('dataFlowLabel')} <span>{values.length}</span></h3>}{values.length > 0 && values.slice(0, 20).map((edge, index) => { const relation = `${endpoint(edge.from)} → ${endpoint(edge.to)}`; return <div key={`${edge.from}-${edge.to}-${index}`}><strong title={relation}>{relation}</strong><span>{labelEdge(edge.kind)} · <EdgeConfidence confidence={edge.confidence} state={edge.state} /> · <ResolutionStateBadge state={edge.state} />{edge.file_path ? ` · ${edge.file_path}${edge.line ? `:${edge.line}` : ''}` : ''}</span></div>})}</div>
}

function compactEndpointLabel(label: string | undefined, id: string): string {
  return label && !label.startsWith('NODE::') && !label.startsWith('UNRS::') ? label : edgeEndpointLabel(id)
}
