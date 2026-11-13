import { Search } from 'lucide-react'
import { useEffect, useState } from 'react'

import { loadEntrypoints, type ProjectScopeFilter } from '../api'
import { Badge, EmptyState, ErrorBanner, Loading, Pagination } from '../components'
import { GraphDetailsPanel } from '../graph_details'
import { useI18n } from '../i18n'
import { ResizableDetailLayout } from '../resizable_detail_layout'
import type { EntrypointResponse, GraphNode } from '../features/graph/types'
import { formatNumber, nodeLabel } from '../utils'

const emptyEntrypoints: EntrypointResponse = { items: [], total: 0, page: 1, page_size: 25, total_pages: 1 }

// EntrypointsPage displays the derived code-entry view under the Code Graph menu.
export function EntrypointsPage({ ready, scope, packageFilter, contextKey = '' }: { ready: boolean; scope?: ProjectScopeFilter; packageFilter: string; contextKey?: string }) {
  const { t } = useI18n()
  const [language, setLanguage] = useState('')
  const [includeTests, setIncludeTests] = useState(false)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const [data, setData] = useState(emptyEntrypoints)
  const [selectedNode, setSelectedNode] = useState<GraphNode>()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!ready) return
    const controller = new AbortController()
    const timer = window.setTimeout(() => {
      setLoading(true)
      setError('')
      loadEntrypoints(scope, packageFilter, { language, includeTests, page, pageSize, signal: controller.signal })
        .then(setData)
        .catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
        .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    }, 200)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [ready, scope, packageFilter, language, includeTests, page, pageSize, contextKey])

  useEffect(() => setPage(1), [scope, packageFilter, language, includeTests, contextKey])

  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('codeEntrypoints') })} />

  return <section className="page page-shell page-table graph-subpage">
    <div className="page-heading page-header"><div><h1>{t('codeEntrypoints')}</h1><p>{t('recordsCount', { count: formatNumber(data.total) })}{data.truncated ? ` · ${t('truncatedResults')}` : ''}</p></div></div>
    <div className="page-toolbar flow-tools"><label className="search-field"><Search size={16} /><input value={language} onChange={(event) => setLanguage(event.target.value)} placeholder={t('language')} /></label><label className="check-control"><input type="checkbox" checked={includeTests} onChange={(event) => setIncludeTests(event.target.checked)} /> {t('includeTestEntrypoints')}</label></div>
    <ErrorBanner message={error} />
    {loading ? <Loading label={t('loadingEntrypoints')} /> : <ResizableDetailLayout className="graph-info-layout" main={<div><div className="table-wrap"><table>
      <thead><tr><th>{t('symbol')}</th><th>{t('entrypointCategory')}</th><th>{t('entrypointKind')}</th><th>{t('file')}</th><th>{t('language')}</th><th>{t('entrypointEvidence')}</th></tr></thead>
      <tbody>{data.items.map((item) => <tr key={item.node.id} className={selectedNode?.id === item.node.id ? 'active' : undefined} onClick={() => setSelectedNode(item.node)}>
        <td><strong>{nodeLabel(item.node)}</strong></td>
        <td>{item.category || t('unknown')}</td>
        <td>{item.kinds.map((kind) => <Badge key={kind} tone="relation">{kind}</Badge>)}</td>
        <td className="mono path-cell" title={item.node.file_path}>{item.node.file_path || t('unknown')}</td><td>{item.node.language || t('unknown')}</td>
        <td><strong>{item.evidence?.map((evidence) => evidence.detail || evidence.type).join(' · ') || t('unknown')}</strong></td>
      </tr>)}</tbody>
      {data.items.length === 0 && <tbody><tr><td colSpan={6}><EmptyState title={t('noEntrypoints')} detail={t('adjustFilters')} /></td></tr></tbody>}
    </table></div><Pagination page={data.page} pageSize={data.page_size} total={data.total} totalPages={data.total_pages} onPageChange={setPage} onPageSizeChange={(value) => { setPageSize(value); setPage(1) }} /></div>} detail={<GraphDetailsPanel node={selectedNode} packageFilter={packageFilter} />} />}
  </section>
}
