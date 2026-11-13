import { Search } from 'lucide-react'
import { useEffect, useMemo, useState, type ReactNode } from 'react'

import { loadContractRelations, type ProjectScopeFilter } from '../api'
import { Badge, EmptyState, ErrorBanner, Loading, Pagination } from '../components'
import { GraphDetailsPanel } from '../graph_details'
import type { ContractRelations, ContractRelation, GraphNode } from '../features/graph/types'
import { useI18n } from '../i18n'
import { edgeEndpointLabel, nodeLabel } from '../utils'
import { ResizableDetailLayout } from '../resizable_detail_layout'

type ContractTab = 'provides' | 'consumes' | 'matches'

// ContractsPage presents contract relations by direction and matching.
export function ContractsPage({ ready, scope, packageFilter, contextKey = '' }: { ready: boolean; scope?: ProjectScopeFilter; packageFilter: string; contextKey?: string }) {
  const { t, labelEdge } = useI18n()
  const [tab, setTab] = useState<ContractTab>('provides')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const [data, setData] = useState<ContractRelations>()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [selectedNode, setSelectedNode] = useState<GraphNode>()
  const [selectedEdge, setSelectedEdge] = useState<ContractRelation['edge']>()

  useEffect(() => {
    if (!ready) return
    const controller = new AbortController()
    setLoading(true)
    setError('')
    loadContractRelations(scope, packageFilter, controller.signal).then(setData).catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) }).finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [ready, scope, packageFilter, contextKey])

  const relations = useMemo(() => (data?.relations || []).filter((relation) => matchesRelation(relation, query, tab)), [data, query, tab])
  const pageRelations = useMemo(() => relations.slice((page - 1) * pageSize, page * pageSize), [relations, page, pageSize])
  useEffect(() => setPage(1), [query, tab, contextKey])
  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('contracts').toLowerCase() })} />

  return <section className="page page-shell page-with-tabs page-table catalog-page contract-page graph-subpage">
    <div className="page-heading page-header"><div><h1>{t('contracts')}</h1><p>{t('contractsHint')}</p></div></div>
    <div className="page-toolbar contract-toolbar"><label className="search-field"><Search size={16} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('searchContracts')} /></label></div>
    <div className="catalog-tabs page-tabs" role="tablist"><TabButton active={tab === 'provides'} onClick={() => setTab('provides')}>{t('providesApi')}</TabButton><TabButton active={tab === 'consumes'} onClick={() => setTab('consumes')}>{t('consumerApis')}</TabButton><TabButton active={tab === 'matches'} onClick={() => setTab('matches')}>{t('contractMatches')}</TabButton></div>
    <ErrorBanner message={error} />
    {loading ? <ResizableDetailLayout className="graph-info-layout" main={<Loading label={t('loadingContracts')} />} detail={<GraphDetailsPanel packageFilter={packageFilter} />} /> : <ResizableDetailLayout className="graph-info-layout" main={<div><RelationTable relations={pageRelations} labelEdge={labelEdge} onSelect={(edge) => { setSelectedEdge(edge); setSelectedNode(undefined) }} /><Pagination page={page} pageSize={pageSize} total={relations.length} totalPages={Math.max(1, Math.ceil(relations.length / pageSize))} onPageChange={setPage} onPageSizeChange={(value) => { setPageSize(value); setPage(1) }} /></div>} detail={<GraphDetailsPanel node={selectedNode} edge={selectedEdge} packageFilter={packageFilter} />} />}
  </section>
}

function TabButton({ active, onClick, children }: { active: boolean; onClick: () => void; children: ReactNode }) {
  return <button type="button" className={active ? 'active' : ''} onClick={onClick}>{children}</button>
}

function RelationTable({ relations, labelEdge, onSelect }: { relations: ContractRelation[]; labelEdge: (kind: string) => string; onSelect: (edge: ContractRelation['edge']) => void }) {
  const { t } = useI18n()
  return <div className="table-wrap"><table><thead><tr><th>{t('from')}</th><th>{t('relation')}</th><th>{t('to')}</th><th>{t('contract')}</th><th>{t('sourceFile')}</th><th>{t('origin')}</th><th>{t('crossRepo')}</th></tr></thead><tbody>{relations.map((relation, index) => <tr key={`${relation.edge.from}-${relation.edge.to}-${relation.edge.kind}-${index}`} onClick={() => onSelect(relation.edge)}><td className="mono path-cell"><strong>{displayNode(relation.from_node, relation.edge.from)}</strong></td><td><Badge tone="relation">{labelEdge(relation.edge.kind)}</Badge></td><td className="mono path-cell"><strong>{displayNode(relation.to_node, relation.edge.to)}</strong></td><td className="mono path-cell"><strong>{relation.to_node?.contract_id || relation.from_node?.contract_id || t('unknown')}</strong></td><td className="mono path-cell">{relation.edge.file_path || t('unknown')}{relation.edge.line ? `:${relation.edge.line}` : ''}</td><td>{relation.edge.origin || t('unknown')}</td><td>{relation.edge.cross_repo ? t('yes') : t('no')}</td></tr>)}</tbody></table>{relations.length === 0 && <EmptyState title={t('noContractRelations')} detail={t('adjustFilters')} />}</div>
}

function displayNode(node: GraphNode | undefined, id: string): string { return node ? nodeLabel(node) : edgeEndpointLabel(id) }
function matchesRelation(relation: ContractRelation, query: string, tab: ContractTab): boolean {
  if (tab === 'provides' && relation.edge.kind !== 'provides') return false
  if (tab === 'consumes' && relation.edge.kind !== 'consumes') return false
  if (tab === 'matches' && relation.edge.kind !== 'matches') return false
  if (!query.trim()) return true
  const text = `${relation.edge.from} ${relation.edge.to} ${relation.edge.kind} ${relation.edge.file_path || ''}`.toLowerCase()
  return text.includes(query.trim().toLowerCase())
}
