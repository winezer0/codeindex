import { useEffect, useId, useState } from 'react'
import { Search, X } from 'lucide-react'

import { searchNodes } from './api'
import { Badge, ErrorBanner } from './components'
import { useI18n, type MessageKey } from './i18n'
import { MultiSelectCandidateOption, MultiSelectCandidatePopover, useCandidatePopoverDismissal } from './multi_select_candidate_popover'
import type { GraphNode } from './features/graph/types'
import { clampFlowDepth, MAX_FLOW_DEPTH, nodeLabel } from './utils'

export type NodePickerResult = {
  node: GraphNode
}

const EMPTY_NODE_KINDS: string[] = []


export function nodeLocation(node: GraphNode, unknown: string): string {
  const file = node.file_path.trim()
  const line = node.start_line > 0 ? `${node.start_line}${node.end_line && node.end_line !== node.start_line ? `-${node.end_line}` : ''}` : unknown
  if (file) return `${file}:${line}`
  return node.package || unknown
}

export function nodeMatchLabel(node: GraphNode, t: (key: MessageKey) => string): string {
  if (!node.matched_field) return ''
  const fields: Record<string, string> = {
    name: t('matchFieldName'),
    qual_name: t('matchFieldQualName'),
    file_path: t('matchFieldFilePath'),
  }
  const kinds: Record<string, string> = {
    exact: t('matchKindExact'),
    prefix: t('matchKindPrefix'),
    contains: t('matchKindContains'),
  }
  return `${fields[node.matched_field] || node.matched_field} · ${kinds[node.match_kind || ''] || node.match_kind || ''}`
}

// FlowDepthControl edits one traversal depth capped at the backend limit.
export function FlowDepthControl({ value, onChange }: { value: number; onChange: (value: number) => void }) {
  const { t } = useI18n()
  const controlId = useId()
  const [draft, setDraft] = useState(String(value))
  useEffect(() => {
    setDraft(String(value))
  }, [value])

  // commitDepth validates the completed value without interrupting multi-digit entry.
  const commitDepth = () => {
    const parsed = Number(draft)
    if (draft.trim() === '' || !Number.isFinite(parsed)) {
      setDraft(String(value))
      return
    }
    const next = clampFlowDepth(parsed)
    setDraft(String(next))
    if (next !== value) onChange(next)
  }

  return (
    <div className="compact-control flow-depth-control">
      <label htmlFor={controlId}>{t('depth')}</label>
      <input
        id={controlId}
        className="depth-input"
        type="number"
        min={1}
        max={MAX_FLOW_DEPTH}
        step={1}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
        onBlur={commitDepth}
        onKeyDown={(event) => {
          if (event.key === 'Enter') event.currentTarget.blur()
        }}
      />
    </div>
  )
}

// NodePicker searches graph nodes and emits a stable node selection.
export function NodePicker({
  label,
  value,
  contextKey = '',
  packageFilter = '',
  nodeKinds = EMPTY_NODE_KINDS,
  onChange,
}: {
  label: string
  value?: GraphNode
  contextKey?: string
  packageFilter?: string
  nodeKinds?: string[]
  onChange: (node?: GraphNode) => void
}) {
  const { t, labelKind } = useI18n()
  const [query, setQuery] = useState(value ? nodeLabel(value) : '')
  const [results, setResults] = useState<NodePickerResult[]>([])
  const [error, setError] = useState('')

  useEffect(() => {
    setResults([])
    setError('')
    if (!value) setQuery('')
  }, [contextKey])

  useEffect(() => {
    if (value && !query) setQuery(nodeLabel(value))
  }, [value, query])

  useEffect(() => {
    if (value || query.trim().length < 2) {
      setResults([])
      setError('')
      return
    }
    const controller = new AbortController()
    const timeout = window.setTimeout(() => {
      const search = searchNodes(query.trim(), 20, controller.signal, packageFilter, nodeKinds).then((values) => values.map((node) => ({ node })))
      search.then(setResults).catch((cause) => {
        if ((cause as Error).name !== 'AbortError') setError((cause as Error).message)
      })
    }, 250)
    return () => {
      window.clearTimeout(timeout)
      controller.abort()
    }
  }, [query, value, contextKey, packageFilter, nodeKinds])

  const select = (node: GraphNode) => {
    setQuery(nodeLabel(node))
    setResults([])
    setError('')
    onChange(node)
  }

  return (
    <div className="node-picker">
      <div className="node-picker-search">
        <label className="search-field">
        <Search size={16} />
        <span className="sr-only">{label}</span>
        <input
          role="combobox"
          aria-expanded={results.length > 0 && !value}
          aria-controls={`${label}-results`}
          value={query}
          onChange={(event) => {
            setQuery(event.target.value)
            onChange(undefined)
          }}
          placeholder={label}
        />
        </label>
      {value && (
        <div className="selected-node">
          <Badge>{labelKind(value.kind)}</Badge>
          <strong>{nodeLabel(value)}</strong>
          <button
            className="icon-button"
            onClick={() => {
              setQuery('')
              onChange(undefined)
            }}
            aria-label={t('clearSelection', { label })}
          >
            <X size={15} />
          </button>
        </div>
      )}
      {results.length > 0 && !value && (
        <div className="node-results" id={`${label}-results`} role="listbox">
          {results.map((result) => {
            return (
              <button type="button" role="option" key={`${result.node.id}-${nodeLocation(result.node, t('unknownLocation'))}`} onClick={() => select(result.node)}>
                <strong>{nodeLabel(result.node)}</strong>
                <span>
                  {labelKind(result.node.kind)} · {nodeLocation(result.node, t('unknownLocation'))}
                </span>
                {nodeMatchLabel(result.node, t) && <small>{nodeMatchLabel(result.node, t)}</small>}
              </button>
            )
          })}
        </div>
      )}
      </div>
      <ErrorBanner message={error} />
    </div>
  )
}

// MultiNodePicker keeps several endpoint selections while sharing NodePicker's search semantics.
export function MultiNodePicker({
  label,
  values,
  contextKey = '',
  packageFilter = '',
  nodeKinds = EMPTY_NODE_KINDS,
  onChange,
}: {
  label: string
  values: GraphNode[]
  contextKey?: string
  packageFilter?: string
  nodeKinds?: string[]
  onChange: (nodes: GraphNode[]) => void
}) {
  const { t, labelKind } = useI18n()
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<NodePickerResult[]>([])
  const [pending, setPending] = useState<GraphNode[]>([])
  const [resultsOpen, setResultsOpen] = useState(false)
  const [searchedQuery, setSearchedQuery] = useState('')
  const [error, setError] = useState('')
  const dismissResults = () => {
    setResultsOpen(false)
    setPending([])
  }
  const candidatePopoverRef = useCandidatePopoverDismissal(resultsOpen, dismissResults)
  useEffect(() => {
    setResults([])
    setSearchedQuery('')
    setPending([])
    setResultsOpen(false)
    setError('')
    setQuery('')
  }, [contextKey, contextKey, packageFilter])
  useEffect(() => {
    setResults([])
    setSearchedQuery('')
    setPending([])
    setError('')
  }, [nodeKinds])
  useEffect(() => {
    if (query.trim().length < 2) {
      setResults([])
      setSearchedQuery('')
      setError('')
      return
    }
    const controller = new AbortController()
    const searchQuery = query.trim()
    const timeout = window.setTimeout(() => {
      const search = searchNodes(searchQuery, 20, controller.signal, packageFilter, nodeKinds).then((nodes) => nodes.map((node) => ({ node })))
      search.then((matches) => {
        if (controller.signal.aborted) return
        setResults(matches)
        setSearchedQuery(searchQuery)
        setError('')
      }).catch((cause) => {
        if (!controller.signal.aborted && (cause as Error).name !== 'AbortError') setError((cause as Error).message)
      })
    }, 250)
    return () => {
      window.clearTimeout(timeout)
      controller.abort()
    }
  }, [query, contextKey, packageFilter, nodeKinds])
  const confirmSelection = () => {
    onChange([...values, ...pending.filter((node) => !values.some((item) => item.id === node.id))])
    setQuery('')
    setResults([])
    setSearchedQuery('')
    setPending([])
    setResultsOpen(false)
    setError('')
  }
  const toggle = (node: GraphNode) => setPending((current) => current.some((item) => item.id === node.id) ? current.filter((item) => item.id !== node.id) : [...current, node])
  const remove = (id: string) => onChange(values.filter((node) => node.id !== id))
  const searchComplete = searchedQuery === query.trim() && query.trim().length >= 2
  const visibleResults = searchComplete ? results.filter((result) => !values.some((node) => node.id === result.node.id)) : []
  const noCandidates = searchComplete && visibleResults.length === 0 && !error
  return (
    <div className="node-picker multi-node-picker">
      <div ref={candidatePopoverRef} className="node-picker-search">
        <div className={`search-field multi-node-input${values.length > 0 ? ' has-selection' : ''}${query ? ' has-query' : ''}`}>
          <Search size={16} />
          <span className="sr-only">{label}</span>
          <div className="selected-node-chips" aria-label={t('recordsCount', { count: values.length })}>
            {values.map((node) => (
              <span className="selected-node-chip" key={node.id} title={nodeLabel(node)}>
                <Badge>{labelKind(node.kind)}</Badge>
                <strong>{nodeLabel(node)}</strong>
                <button type="button" onClick={() => remove(node.id)} aria-label={t('clearSelection', { label: nodeLabel(node) })}>
                  <X size={13} />
                </button>
              </span>
            ))}
          </div>
          <input role="combobox" aria-label={label} aria-expanded={resultsOpen && (visibleResults.length > 0 || noCandidates)} aria-controls={`${label}-results`} value={query} onFocus={() => setResultsOpen(true)} onChange={(event) => { setQuery(event.target.value); setError(''); setResultsOpen(true) }} placeholder={values.length > 0 ? '' : label} />
          {values.length > 0 && (
            <button type="button" className="multi-picker-clear" onClick={() => onChange([])}>
              {t('clearAll')}
            </button>
          )}
        </div>
      <MultiSelectCandidatePopover id={`${label}-results`} open={resultsOpen && (visibleResults.length > 0 || noCandidates)} selectedCount={pending.length} confirmLabel={t('confirm')} onConfirm={confirmSelection} emptyMessage={noCandidates ? t('noNodeCandidates') : undefined}>
          {visibleResults
            .map((result) => {
              return (
                <MultiSelectCandidateOption selected={pending.some((node) => node.id === result.node.id)} onToggle={() => toggle(result.node)} key={result.node.id}>
                    <strong>{nodeLabel(result.node)}</strong>
                    <span>{labelKind(result.node.kind)} · {nodeLocation(result.node, t('unknownLocation'))}</span>
                    {nodeMatchLabel(result.node, t) && <small>{nodeMatchLabel(result.node, t)}</small>}
                </MultiSelectCandidateOption>
              )
            })}
      </MultiSelectCandidatePopover>
      </div>
      <ErrorBanner message={error} />
    </div>
  )
}

export { FlowDiagnostics, FlowPairDiagnostics, FlowPathList } from './flow_path_results'
export { Related, SourceCodePanel } from './flow_source_components'
