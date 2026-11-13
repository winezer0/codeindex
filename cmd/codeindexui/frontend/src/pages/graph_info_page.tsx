import { Search } from 'lucide-react'
import { useEffect, useState } from 'react'

import { loadEdges, loadNodes, loadUNRS, type ProjectScopeFilter } from '../api'
import { Badge, CheckboxFilter, EmptyState, ErrorBanner, Loading, Pagination } from '../components'
import { GraphDetailsPanel } from '../graph_details'
import { NodeEnumBadge, declarationOriginMessageKeys, moduleClassMessageKeys, resolutionStateMessageKeys } from '../node_classification'
import { defaultFilterSelection, preferredEdgeKinds, preferredNodeKinds } from '../filter_defaults'
import { graphFlowControl, graphFlowData, type GraphEdge, type GraphInfoResponse, type GraphNode } from '../features/graph/types'
import { useI18n } from '../i18n'
import { ResizableDetailLayout } from '../resizable_detail_layout'
import { edgeEndpointLabel, formatNumber, nodeLabel, unrsNodeLabel } from '../utils'
import { useGraphFilterCatalog } from '../graph_filter_catalog'

const emptyNodes: GraphInfoResponse<GraphNode> = { items: [], total: 0, page: 1, page_size: 25, total_pages: 1, kinds: [] }
const emptyEdges: GraphInfoResponse<GraphEdge> = { items: [], total: 0, page: 1, page_size: 25, total_pages: 1, kinds: [] }

export function GraphInfoPage({ mode, ready, scope, packageFilter, contextKey = '' }: { mode: 'nodes' | 'edges'; ready: boolean; scope?: ProjectScopeFilter; packageFilter: string; contextKey?: string }) {
  const { t, labelKind, labelEdge } = useI18n()
  const [query, setQuery] = useState('')
  const [unrs, setUnrs] = useState(false)
  const [kinds, setKinds] = useState<string[]>([])
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const [nodes, setNodes] = useState(emptyNodes)
  const [edges, setEdges] = useState(emptyEdges)
  const [unrsNodes, setUnrsNodes] = useState(emptyNodes)
  const [unrsEdges, setUnrsEdges] = useState(emptyEdges)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [selectedNode, setSelectedNode] = useState<GraphNode>()
  const [selectedEdge, setSelectedEdge] = useState<GraphEdge>()
  const data = unrs ? (mode === 'nodes' ? unrsNodes : unrsEdges) : (mode === 'nodes' ? nodes : edges)
  const { catalog, error: catalogError } = useGraphFilterCatalog(ready, scope, packageFilter, contextKey)
  const title = mode === 'nodes' ? t('nodeInfo') : t('edgeInfo')
  const filterOptions = mode === 'nodes' ? (catalog?.node_kinds || []) : (catalog?.edge_kinds || [])
  const controlFlowKinds = data.flow_kinds?.[graphFlowControl] || []
  const dataFlowKinds = data.flow_kinds?.[graphFlowData] || []
  const controlFlowKindSet = new Set(controlFlowKinds.map((kind) => kind.toLowerCase()))
  const dataFlowKindSet = new Set(dataFlowKinds.map((kind) => kind.toLowerCase()))
  const otherFlowKinds = data.kinds.filter((kind) => !controlFlowKindSet.has(kind.toLowerCase()) && !dataFlowKindSet.has(kind.toLowerCase()))

  useEffect(() => {
    if (!ready) return
    const controller = new AbortController()
    const timer = window.setTimeout(() => {
      setError('')
      setLoading(true)
      const options = { query, kind: kinds.join(','), page, pageSize, signal: controller.signal }
      const request = unrs ? loadUNRS(scope, packageFilter, mode, options) : mode === 'nodes' ? loadNodes(scope, packageFilter, options) : loadEdges(scope, packageFilter, { ...options, includeUNRS: false })
      request.then((result) => {
        if (mode === 'nodes') {
          if (unrs) setUnrsNodes(result as GraphInfoResponse<GraphNode>)
          else setNodes(result as GraphInfoResponse<GraphNode>)
        } else if (unrs) setUnrsEdges(result as GraphInfoResponse<GraphEdge>)
        else setEdges(result as GraphInfoResponse<GraphEdge>)
      }).catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
        .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    }, 200)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [ready, mode, unrs, scope, packageFilter, query, kinds, page, pageSize, contextKey])

  useEffect(() => setPage(1), [mode, unrs, query, kinds, contextKey])
  const switchDataset = (value: boolean) => {
    setUnrs(value)
    setKinds([])
    setPage(1)
    setSelectedNode(undefined)
    setSelectedEdge(undefined)
  }
  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: title.toLowerCase() })} />

  return <section className="page page-shell page-with-tabs page-table graph-subpage">
    <div className="page-heading page-header"><div><h1>{title}</h1><p>{t('recordsCount', { count: formatNumber(data.total) })}{data.truncated ? ` · ${t('truncatedResults')}` : ''}</p></div>
    </div>
      <div className="page-toolbar flow-tools"><label className="search-field"><Search size={16} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={unrs ? t('searchUnrs') : t('searchGraphInfo')} /></label>
        <CheckboxFilter label={t('filterByType')} options={filterOptions} selected={kinds} labelFor={mode === 'nodes' ? labelKind : labelEdge} defaultValues={defaultFilterSelection(filterOptions, mode === 'nodes' ? preferredNodeKinds : preferredEdgeKinds)} presets={mode === 'edges' ? [{ label: t('edgeFlowControl'), values: controlFlowKinds }, { label: t('edgeFlowData'), values: dataFlowKinds }, { label: t('edgeFlowOther'), values: otherFlowKinds }] : []} onChange={(values) => { setKinds(values); setPage(1) }} />
      </div>
    <div className="catalog-tabs page-tabs graph-info-tabs" role="tablist">
      <button type="button" role="tab" aria-selected={!unrs} className={!unrs ? 'active' : ''} onClick={() => switchDataset(false)}>{title}</button>
      <button type="button" role="tab" aria-selected={unrs} className={unrs ? 'active' : ''} onClick={() => switchDataset(true)}>{mode === 'nodes' ? t('unrsNodes') : t('unrsEdges')}</button>
    </div>
    <ErrorBanner message={error || catalogError} />
    {loading ? <Loading label={unrs ? t('loadingUnrs') : t('loadingGraphInfo')} /> : <ResizableDetailLayout className="graph-info-layout" main={<div><div className="table-wrap"><table>
      {mode === 'nodes' ? unrs ? <><thead><tr><th>{t('unrsName')}</th><th>{t('kind')}</th><th>{t('package')}</th><th>{t('language')}</th><th>{t('moduleClass')}</th><th>{t('resolutionState')}</th><th>{t('declarationOrigin')}</th><th>{t('scope')}</th></tr></thead><tbody>{unrsNodes.items.map((node) => <tr key={node.id} className={selectedNode?.id === node.id ? 'active' : undefined} onClick={() => { setSelectedNode(node); setSelectedEdge(undefined) }}><td><strong>{unrsNodeLabel(node)}</strong></td><td><Badge tone="unresolved">{labelKind(node.kind)}</Badge></td><td className="mono path-cell">{node.package || t('unknown')}</td><td>{node.language || t('unknown')}</td><td><NodeEnumBadge value={node.module_class} keys={moduleClassMessageKeys} /></td><td><NodeEnumBadge value={node.resolution_state} keys={resolutionStateMessageKeys} /></td><td><NodeEnumBadge value={node.declaration_origin} keys={declarationOriginMessageKeys} /></td><td className="mono path-cell">{node.scope_id || t('allProjects')}</td></tr>)}</tbody></> : <><thead><tr><th>{t('symbol')}</th><th>{t('kind')}</th><th>{t('file')}</th><th>{t('package')}</th><th>{t('language')}</th><th>{t('moduleClass')}</th><th>{t('resolutionState')}</th><th>{t('declarationOrigin')}</th><th>{t('lines')}</th></tr></thead><tbody>{nodes.items.map((node) => <tr key={node.id} className={selectedNode?.id === node.id ? 'active' : undefined} onClick={() => { setSelectedNode(node); setSelectedEdge(undefined) }}><td><strong>{nodeLabel(node)}</strong></td><td><Badge>{labelKind(node.kind)}</Badge></td><td className="mono path-cell" title={node.file_path}>{node.file_path || t('unknown')}</td><td className="mono path-cell">{node.package || t('unknown')}</td><td>{node.language || t('unknown')}</td><td><NodeEnumBadge value={node.module_class} keys={moduleClassMessageKeys} /></td><td><NodeEnumBadge value={node.resolution_state} keys={resolutionStateMessageKeys} /></td><td><NodeEnumBadge value={node.declaration_origin} keys={declarationOriginMessageKeys} /></td><td>{node.start_line}{node.end_line && node.end_line !== node.start_line ? `–${node.end_line}` : ''}</td></tr>)}</tbody></> : unrs ? <><thead><tr><th>{t('from')}</th><th>{t('kind')}</th><th>{t('unrsTarget')}</th><th>{t('sourceFile')}</th><th>{t('line')}</th><th>{t('origin')}</th><th>{t('candidateNodes')}</th></tr></thead><tbody>{unrsEdges.items.map((edge, index) => <tr key={`${edge.from}-${edge.to}-${edge.kind}-${index}`} className={selectedEdge === edge ? 'active' : undefined} onClick={() => { setSelectedEdge(edge); setSelectedNode(undefined) }}><td className="mono path-cell" title={edge.from}><strong>{edgeEndpointLabel(edge.from)}</strong></td><td><Badge tone="relation">{labelEdge(edge.kind)}</Badge></td><td className="mono path-cell" title={edge.to}>{edgeEndpointLabel(edge.to)}</td><td className="mono path-cell">{edge.file_path || t('unknown')}</td><td>{edge.line || '—'}</td><td>{edge.origin || t('unknown')}</td><td>{edge.candidate_node_ids?.length || 0}</td></tr>)}</tbody></> : <><thead><tr><th>{t('from')}</th><th>{t('kind')}</th><th>{t('to')}</th><th>{t('file')}</th><th>{t('line')}</th><th>{t('origin')}</th><th>{t('state')}</th></tr></thead><tbody>{edges.items.map((edge, index) => <tr key={`${edge.from}-${edge.to}-${edge.kind}-${index}`} className={selectedEdge === edge ? 'active' : undefined} onClick={() => { setSelectedEdge(edge); setSelectedNode(undefined) }}><td className="mono path-cell" title={edge.from}><strong>{edgeEndpointLabel(edge.from)}</strong></td><td><Badge tone="relation">{labelEdge(edge.kind)}</Badge></td><td className="mono path-cell" title={edge.to}>{edgeEndpointLabel(edge.to)}</td><td className="mono path-cell">{edge.file_path || t('unknown')}</td><td>{edge.line || '—'}</td><td>{edge.origin || t('unknown')}</td><td>{edge.state || t('unknown')}</td></tr>)}</tbody></>}
      {data.items.length === 0 && <tbody><tr><td colSpan={mode === 'nodes' ? (unrs ? 8 : 9) : 7}><EmptyState title={unrs ? t('noUnrs') : t('noGraphInfo')} detail={t('adjustFilters')} /></td></tr></tbody>}
    </table></div><Pagination page={data.page} pageSize={data.page_size} total={data.total} totalPages={data.total_pages} onPageChange={setPage} onPageSizeChange={(value) => { setPageSize(value); setPage(1) }} /></div>} detail={<GraphDetailsPanel node={selectedNode} edge={selectedEdge} packageFilter={packageFilter} />} />}
  </section>
}
