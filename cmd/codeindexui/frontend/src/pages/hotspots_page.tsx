import { useEffect, useState } from 'react'
import { ArrowDown, ArrowUp, ArrowUpDown, FileSearch } from 'lucide-react'

import { loadHotspots } from '../api'
import { Badge, CheckboxFilter, EmptyState, ErrorBanner, HelpTooltip, Loading, Pagination } from '../components'
import { defaultFilterSelection, preferredNodeKinds } from '../filter_defaults'
import { useGraphFilterCatalog } from '../graph_filter_catalog'
import { GraphDetailsPanel } from '../graph_details'
import { NodeEnumBadge, moduleClassMessageKeys } from '../node_classification'
import type { GraphNode, HotspotResponse, HotspotSortBy, HotspotSortOrder } from '../features/graph/types'
import type { GraphProject } from '../features/workspace/types'
import { formatNumber, nodeLabel } from '../utils'
import { useI18n, type MessageKey } from '../i18n'
import { ResizableDetailLayout } from '../resizable_detail_layout'

const factorLabels: Record<string, MessageKey> = {
  fan_in: 'hotspotFactorFanIn',
  project_fan_out: 'hotspotFactorProject',
  external_fan_out: 'hotspotFactorExternal',
  unknown_fan_out: 'hotspotFactorUnknown',
  entrypoint_reachable: 'hotspotFactorEntrypoint',
}

// HotspotsPage displays canonical scores and the call metrics used to explain them.
export function HotspotsPage({ ready, scope, packageFilter = '', contextKey = '' }: { ready: boolean; scope?: GraphProject; packageFilter?: string; contextKey?: string }) {
  const { t, labelKind } = useI18n()
  const [data, setData] = useState<HotspotResponse>()
  const [file, setFile] = useState('')
  const [nodeKinds, setNodeKinds] = useState<string[]>([])
  const [entrypointOnly, setEntrypointOnly] = useState(false)
  const [includeExternal, setIncludeExternal] = useState(false)
  const [sorting, setSorting] = useState<{ by: HotspotSortBy; order: HotspotSortOrder }>({ by: 'score', order: 'desc' })
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [selectedNode, setSelectedNode] = useState<GraphNode>()
  const { catalog, error: catalogError } = useGraphFilterCatalog(ready, scope, packageFilter, contextKey)
  const hotspotNodeKinds = (catalog?.callable_node_kinds || []).filter((kind) => kind === 'function' || kind === 'method')

  useEffect(() => {
    if (!ready) return
    const controller = new AbortController()
    setLoading(true)
    setError('')
    loadHotspots(scope ?? null, packageFilter, { file, nodeKind: nodeKinds.join(','), entrypointOnly, includeExternal, sortBy: sorting.by, sortOrder: sorting.order, page, pageSize, signal: controller.signal })
      .then(setData)
      .catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
      .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [ready, scope?.scope_id, packageFilter, file, nodeKinds, entrypointOnly, includeExternal, sorting, page, pageSize, contextKey])

  useEffect(() => {
    setData(undefined)
    setSelectedNode(undefined)
    setPage(1)
  }, [contextKey])

  useEffect(() => setPage(1), [scope?.scope_id, packageFilter, file, nodeKinds, entrypointOnly])

  // changeSort toggles the active metric or starts a different metric descending.
  const changeSort = (by: HotspotSortBy) => {
    setSorting((current) => ({ by, order: current.by === by && current.order === 'desc' ? 'asc' : 'desc' }))
    setPage(1)
  }

  // sortHeader keeps sorting controls separate from the adjacent metric help button.
  const sortHeader = (by: HotspotSortBy, label: string) => {
    const active = sorting.by === by
    const nextAscending = active && sorting.order === 'desc'
    return <button type="button" className="sort-button" onClick={() => changeSort(by)} title={t(nextAscending ? 'hotspotSortAscending' : 'hotspotSortDescending', { column: label })} aria-label={t(nextAscending ? 'hotspotSortAscending' : 'hotspotSortDescending', { column: label })}>
      {label}{active ? (sorting.order === 'asc' ? <ArrowUp size={14} aria-hidden="true" /> : <ArrowDown size={14} aria-hidden="true" />) : <ArrowUpDown size={14} aria-hidden="true" />}
    </button>
  }

  const openCallers = (id: string) => {
    const url = new URL(location.href)
    url.searchParams.set('view', 'flow')
    url.searchParams.set('flow_tab', 'callers')
    url.searchParams.set('flow_caller_root_id', id)
    history.pushState(null, '', url)
    dispatchEvent(new PopStateEvent('popstate'))
  }

  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('hotspots').toLowerCase() })} />
  return <section className="page page-shell page-no-tabs page-table graph-subpage">
    <div className="page-heading page-header"><div><h1>{t('hotspots')}</h1><p>{t('hotspotsHint')}</p></div></div>
    <div className="page-toolbar hotspot-filters">
        <label className="search-field"><FileSearch size={16} /><input value={file} onChange={(event) => setFile(event.target.value)} placeholder={t('hotspotFileFilter')} aria-label={t('hotspotFileFilter')} /></label>
        <CheckboxFilter label={t('hotspotNodeKind')} options={hotspotNodeKinds} selected={nodeKinds} labelFor={labelKind} defaultValues={defaultFilterSelection(hotspotNodeKinds, preferredNodeKinds)} onChange={(values) => { setNodeKinds(values); setPage(1) }} />
        <label className="check-control"><input type="checkbox" checked={entrypointOnly} onChange={(event) => setEntrypointOnly(event.target.checked)} /> {t('entrypointOnly')}</label>
        <label className="check-control"><input type="checkbox" checked={includeExternal} onChange={(event) => { setIncludeExternal(event.target.checked); setPage(1) }} /> {t('hotspotIncludeExternal')}</label>
    </div>
    <ErrorBanner message={error || catalogError} />
    {loading && <Loading label={t('loadingHotspots')} />}
    {data && !data.available && <div className="notice">{data.reason || t('hotspotsUnavailable')}</div>}
    {data?.truncated && data.truncation_reason === 'scan_budget' && <div className="notice">{t('hotspotsTruncated')}</div>}
    {data?.available && !loading ? <ResizableDetailLayout className="graph-info-layout" main={<div><div className="table-wrap"><table className="hotspot-table"><caption className="sr-only">{t('hotspots')}</caption>
      <thead><tr><th>{t('rank')}</th><th>{t('symbol')}</th><th>{t('moduleClass')}</th><th>{t('location')}</th>
        <th scope="col" aria-label={t('score')} aria-sort={sorting.by === 'score' ? (sorting.order === 'asc' ? 'ascending' : 'descending') : 'none'}><span className="property-label">{sortHeader('score', t('score'))}<HelpTooltip label={t('score')} help={`${t('hotspotScoreVersion')}: ${data.score_version}\n${t('hotspotScoreHelp')}`} /></span></th>
        <th scope="col" aria-label="fan-in" aria-sort={sorting.by === 'fan_in' ? (sorting.order === 'asc' ? 'ascending' : 'descending') : 'none'}><span className="property-label">{sortHeader('fan_in', 'fan-in')}<HelpTooltip label="fan-in" help={t('hotspotFanInHelp')} /></span></th>
        <th scope="col" aria-label="fan-out" aria-sort={sorting.by === 'fan_out' ? (sorting.order === 'asc' ? 'ascending' : 'descending') : 'none'}><span className="property-label">{sortHeader('fan_out', 'fan-out')}<HelpTooltip label="fan-out" help={t('hotspotFanOutHelp')} /></span></th>
        <th><span className="property-label">{t('entrypointReachable')}<HelpTooltip label={t('entrypointReachable')} help={t('hotspotEntrypointHelp')} /></span></th>
        <th>{t('hotspotFactors')}</th><th>{t('actions')}</th></tr></thead>
      <tbody>{data.hotspots.map((hotspot, index) => <tr key={hotspot.node.id} className={selectedNode?.id === hotspot.node.id ? 'active' : undefined} onClick={() => setSelectedNode(hotspot.node)}>
        <td>{(data.page - 1) * data.page_size + index + 1}</td><td><button type="button" className="table-link" onClick={() => setSelectedNode(hotspot.node)}><strong>{nodeLabel(hotspot.node)}</strong></button></td>
        <td><NodeEnumBadge value={hotspot.node.module_class} keys={moduleClassMessageKeys} /></td>
        <td className="mono path-cell">{hotspot.node.file_path}:{hotspot.node.start_line}</td><td className="hotspot-score">{formatNumber(hotspot.score)}</td>
        <td>{formatNumber(hotspot.fan_in)}</td>
        <td><span className="property-label" onClick={(event) => event.stopPropagation()}>{formatNumber(hotspot.fan_out)}<HelpTooltip label={t('hotspotCallBreakdownLabel')} help={t('hotspotCallBreakdown', { total: hotspot.fan_out, project: hotspot.project_fan_out, external: hotspot.external_fan_out, unknown: hotspot.unknown_fan_out })} /></span></td>
        <td><Badge tone={hotspot.entrypoint_reachable ? 'relation' : undefined}>{hotspot.entrypoint_reachable ? t('yes') : t('no')}</Badge></td>
        <td><div className="hotspot-factors">{hotspot.factor_details.map((factor) => {
          const label = factorLabels[factor.name] ? t(factorLabels[factor.name]) : factor.name
          const help = factor.transform
            ? t('hotspotExternalContribution', { value: formatNumber(factor.value), contribution: formatNumber(factor.contribution) })
            : t('hotspotLinearContribution', { value: formatNumber(factor.value), weight: formatNumber(factor.weight), contribution: formatNumber(factor.contribution) })
          return <span key={factor.name} title={`${label}: ${help}`}><Badge>{label} +{formatNumber(factor.contribution)}</Badge></span>
        })}</div></td>
        <td><button type="button" className="text-button" onClick={(event) => { event.stopPropagation(); openCallers(hotspot.node.id) }}>{t('viewCallers')}</button></td>
      </tr>)}</tbody>
    </table>{data.hotspots.length === 0 && <EmptyState title={t('noHotspots')} detail={t('adjustFilters')} />}</div><Pagination page={data.page} pageSize={data.page_size} total={data.total} totalPages={data.total_pages} onPageChange={setPage} onPageSizeChange={(value) => { setPageSize(value); setPage(1) }} /></div>} detail={<GraphDetailsPanel node={selectedNode} packageFilter={packageFilter} />} /> : <ResizableDetailLayout className="graph-info-layout" main={<div />} detail={<GraphDetailsPanel node={selectedNode} packageFilter={packageFilter} />} />}
  </section>
}
