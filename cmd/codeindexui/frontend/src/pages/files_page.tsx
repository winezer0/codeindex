import { useEffect, useRef, useState } from 'react'
import { ArrowDownAZ, ArrowUpAZ, FileSearch } from 'lucide-react'

import { loadFiles, loadImportBindings, loadSource } from '../api'
import { Badge, CheckboxFilter, EmptyState, ErrorBanner, Loading, Pagination } from '../components'
import { GraphDetailsPanel } from '../graph_details'
import type { FileListResponse, FileSummary, SourceResponse } from '../features/graph/types'
import type { GraphProject } from '../features/workspace/types'
import type { ImportBinding } from '../import_types'
import { formatBytes, formatNumber } from '../utils'
import { useI18n } from '../i18n'
import { ResizableDetailLayout } from '../resizable_detail_layout'

const empty: FileListResponse = { files: [], total: 0, page: 1, page_size: 25, total_pages: 1, total_size: 0, truncated: false, languages: [] }
export const unknownLanguageFilter = '__unknown__'

export function FilesPage({ ready, scope, packageFilter = '', contextKey = '' }: { ready: boolean; scope?: GraphProject; packageFilter?: string; contextKey?: string }) {
  const { t } = useI18n()
  const [data, setData] = useState<FileListResponse>(empty)
  const [query, setQuery] = useState(() => new URLSearchParams(location.search).get('file') || '')
  const targetLine = Number(new URLSearchParams(location.search).get('line')) || 0
  const [languages, setLanguages] = useState<string[]>([])
  const [sort, setSort] = useState('path')
  const [order, setOrder] = useState<'asc' | 'desc'>('asc')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(25)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [source, setSource] = useState<SourceResponse>()
  const [selectedFile, setSelectedFile] = useState(() => new URLSearchParams(location.search).get('file') || '')
  const [selectedFileInfo, setSelectedFileInfo] = useState<FileSummary>()
  const [selectedFileLine, setSelectedFileLine] = useState(targetLine > 0 ? targetLine : 1)
  const [selectedFileSource, setSelectedFileSource] = useState<SourceResponse>()
  const [imports, setImports] = useState<ImportBinding[]>([])
  const [importsLoading, setImportsLoading] = useState(false)
  const [importsError, setImportsError] = useState('')
  const previousContextKey = useRef(contextKey)

  useEffect(() => setPage(1), [query, languages, sort, order, packageFilter, scope?.scope_id, contextKey])
  useEffect(() => {
    if (previousContextKey.current === contextKey) return
    previousContextKey.current = contextKey
    setData(empty)
    setSelectedFile('')
    setSelectedFileInfo(undefined)
    setSource(undefined)
    setSelectedFileSource(undefined)
    setImports([])
    setImportsError('')
  }, [contextKey])
  useEffect(() => {
    if (!ready) return
    const controller = new AbortController()
    const timer = window.setTimeout(() => {
      setLoading(true)
      setError('')
      loadFiles(scope ?? null, packageFilter, { query, language: languages.join(','), sort, order, page, pageSize, signal: controller.signal })
        .then(setData)
        .catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
        .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    }, 180)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [ready, scope?.scope_id, packageFilter, query, languages, sort, order, page, pageSize, contextKey])

  useEffect(() => {
    if (!ready || targetLine < 1 || !query.trim()) {
      setSource(undefined)
      return
    }
    const controller = new AbortController()
    loadSource(query, targetLine, 5, controller.signal).then(setSource).catch((cause) => {
      if ((cause as Error).name !== 'AbortError') setError((cause as Error).message)
    })
    return () => controller.abort()
  }, [ready, query, targetLine, contextKey])

  useEffect(() => {
    if (!ready || !selectedFile) {
      setSelectedFileSource(undefined)
      return
    }
    const controller = new AbortController()
    loadSource(selectedFile, selectedFileLine, 8, controller.signal).then(setSelectedFileSource).catch((cause) => {
      if ((cause as Error).name !== 'AbortError') setError((cause as Error).message)
    })
    return () => controller.abort()
  }, [ready, selectedFile, selectedFileLine, contextKey])

  useEffect(() => {
    if (!ready || !selectedFile) {
      setImports([])
      setImportsLoading(false)
      setImportsError('')
      return
    }
    const controller = new AbortController()
    setImports([])
    setImportsLoading(true)
    setImportsError('')
    loadImportBindings(selectedFile, selectedFileInfo ?? scope ?? null, controller.signal).then(setImports).catch((cause) => {
      if ((cause as Error).name !== 'AbortError') setImportsError((cause as Error).message)
    }).finally(() => { if (!controller.signal.aborted) setImportsLoading(false) })
    return () => controller.abort()
  }, [ready, selectedFile, selectedFileInfo, scope?.workspace_id, scope?.repo_prefix, scope?.project_id, scope?.scope_id, contextKey])

  const toggleSort = (field: string) => {
    if (sort === field) setOrder((value) => value === 'asc' ? 'desc' : 'asc')
    else { setSort(field); setOrder('asc') }
  }

  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('files').toLowerCase() })} />
  return <section className="page page-shell page-no-tabs page-table graph-subpage">
    <div className="page-heading page-header"><div><h1>{t('projectFiles')}</h1><p>{t('filesCount', { shown: formatNumber(data.files.length), total: formatNumber(data.total) })} · {formatBytes(data.total_size)}</p></div></div>
    <div className="page-toolbar file-filters"><label className="search-field"><FileSearch size={16} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('filterFiles')} /></label><CheckboxFilter label={t('language')} options={data.languages} selected={languages} labelFor={(value) => value === unknownLanguageFilter ? t('unknown') : value} defaultValues={[]} onChange={(values) => { setLanguages(values); setPage(1) }} /></div>
    <ErrorBanner message={error} />
    {targetLine > 0 && <div className="notice" role="status">{t('targetFile')}: <span className="mono">{query}</span> · {t('targetLine')}: {targetLine}</div>}
    {source && <div className="panel source-preview" aria-label={`${source.path}:${source.target_line}`}><div className="panel-heading"><h2>{t('source')}</h2><span className="mono">{source.path}:{source.target_line}</span></div><pre>{source.lines.map((item) => <span key={item.number} className={item.target ? 'source-line target' : 'source-line'}><strong>{String(item.number).padStart(5, ' ')}</strong> {item.text}{'\n'}</span>)}</pre></div>}
    {data.truncated && <div className="notice">{t('truncatedResults')}</div>}
    {loading ? <ResizableDetailLayout className="graph-info-layout" main={<Loading label={t('loadingFiles')} />} detail={<GraphDetailsPanel packageFilter={packageFilter} />} /> : <ResizableDetailLayout className="graph-info-layout" main={<div>
      <div className="table-wrap"><table><caption className="sr-only">{t('projectFiles')}</caption>
        <thead><tr><th><button type="button" className="sort-button" onClick={() => toggleSort('path')}>{t('path')}{sort === 'path' && (order === 'asc' ? <ArrowDownAZ size={14} /> : <ArrowUpAZ size={14} />)}</button></th><th>{t('project')}</th><th><button type="button" className="sort-button" onClick={() => toggleSort('language')}>{t('language')}</button></th><th><button type="button" className="sort-button" onClick={() => toggleSort('symbols')}>{t('symbols')}</button></th><th><button type="button" className="sort-button" onClick={() => toggleSort('size')}>{t('size')}</button></th></tr></thead>
        <tbody>{data.files.map((file) => <tr id={`file-${encodeURIComponent(`${file.scope_id}-${file.path}`)}`} key={`${file.scope_id}-${file.path}`} className={file.path === selectedFile && file.scope_id === selectedFileInfo?.scope_id ? 'active' : undefined} onClick={() => { setSelectedFile(file.path); setSelectedFileInfo(file); setSelectedFileLine(1) }}><td className="mono path-cell" title={file.path}>{file.path}</td><td className="mono path-cell">{file.project_id || file.scope_id || t('unknown')}</td><td><Badge>{file.language || t('unknown')}</Badge></td><td>{formatNumber(file.node_count)}</td><td>{formatBytes(file.size)}</td></tr>)}</tbody>
      </table>{data.files.length === 0 && <EmptyState title={t('noMatchingFiles')} detail={t('adjustFilters')} />}</div>
      <Pagination page={data.page} pageSize={data.page_size} total={data.total} totalPages={data.total_pages} onPageChange={setPage} onPageSizeChange={(value) => { setPageSize(value); setPage(1) }} />
    </div>} detail={<GraphDetailsPanel file={selectedFile} source={selectedFileSource} imports={imports} importsLoading={importsLoading} importsError={importsError} packageFilter={packageFilter} onImportSelect={(binding) => setSelectedFileLine(binding.start_line || 1)} />} />}
  </section>
}
