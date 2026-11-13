import { useEffect, useState } from 'react'
import { Search, X } from 'lucide-react'

import { resolveFlowAnchors, searchNodes } from './api'
import { Badge, ErrorBanner } from './components'
import { nodeLocation, nodeMatchLabel, type NodePickerResult } from './flow_components'
import { useI18n } from './i18n'
import { MultiSelectCandidateOption, MultiSelectCandidatePopover, useCandidatePopoverDismissal } from './multi_select_candidate_popover'
import type { FlowAnchorCandidate, FlowAnchorOccurrence } from './features/flow/types'
import type { GraphNode } from './features/graph/types'
import { nodeLabel } from './utils'

const EMPTY_NODE_KINDS: string[] = []

const RELATION_RANK: Record<NonNullable<FlowAnchorCandidate['relation']>, number> = { exact: 0, contained: 1, enclosing: 2, container: 3 }

function nodeKindRank(node: GraphNode): number {
  return node.kind === 'function' || node.kind === 'method' ? 0 : 1
}

function compareNodes(left: GraphNode, right: GraphNode): number {
  return nodeKindRank(left) - nodeKindRank(right)
    || left.file_path.localeCompare(right.file_path)
    || left.start_line - right.start_line
    || nodeLabel(left).localeCompare(nodeLabel(right))
    || left.id.localeCompare(right.id)
}

function compareAnchorCandidates(left: FlowAnchorCandidate, right: FlowAnchorCandidate): number {
  return Number(right.recommended) - Number(left.recommended)
    || Number(right.kind === 'call_target') - Number(left.kind === 'call_target')
    || (left.relation ? RELATION_RANK[left.relation] : 4) - (right.relation ? RELATION_RANK[right.relation] : 4)
    || compareNodes(left.node, right.node)
}

function sortAnchorOccurrences(values: FlowAnchorOccurrence[]): FlowAnchorOccurrence[] {
  return values
    .map((occurrence) => ({ ...occurrence, candidates: occurrence.candidates.filter((candidate) => candidate.queryable).sort(compareAnchorCandidates) }))
    .filter((occurrence) => occurrence.candidates.length > 0)
    .sort((left, right) => compareAnchorCandidates(left.candidates[0], right.candidates[0]))
}

// FlowEndpointPicker uses one input surface for database-node and source-code endpoint discovery.
export function FlowEndpointPicker({
  label,
  role,
  values,
  codeMode,
  contextKey,
  packageFilter,
  nodeKinds = EMPTY_NODE_KINDS,
  onChange,
}: {
  label: string
  role: 'source' | 'sink'
  values: GraphNode[]
  codeMode: boolean
  contextKey?: string
  packageFilter?: string
  nodeKinds?: string[]
  onChange: (nodes: GraphNode[]) => void
}) {
  const { t, labelKind } = useI18n()
  const [query, setQuery] = useState('')
  const [nodeResults, setNodeResults] = useState<NodePickerResult[]>([])
  const [occurrences, setOccurrences] = useState<FlowAnchorOccurrence[]>([])
  const [pending, setPending] = useState<GraphNode[]>([])
  const [resultsOpen, setResultsOpen] = useState(false)
  const [searchedQuery, setSearchedQuery] = useState('')
  const [error, setError] = useState('')
  const dismissResults = () => {
    setResultsOpen(false)
    setPending([])
  }
  const candidatePopoverRef = useCandidatePopoverDismissal(resultsOpen, dismissResults)

  const clearResults = () => {
    setNodeResults([])
    setOccurrences([])
    setSearchedQuery('')
    setPending([])
    setResultsOpen(false)
    setError('')
  }

  useEffect(() => {
    setNodeResults([])
    setOccurrences([])
    setSearchedQuery('')
    setPending([])
    setError('')
  }, [codeMode, nodeKinds])
  useEffect(() => {
    clearResults()
    setQuery('')
  }, [contextKey, packageFilter])
  useEffect(() => {
    if (query.trim().length < 2) {
      clearResults()
      return
    }
    const controller = new AbortController()
    const searchQuery = query.trim()
    const timeout = window.setTimeout(() => {
          const search = codeMode
        ? resolveFlowAnchors(role === 'source' ? { source_patterns: [searchQuery], node_kinds: nodeKinds } : { sink_patterns: [searchQuery], node_kinds: nodeKinds }, controller.signal, packageFilter).then((result) => {
            if (controller.signal.aborted) return
            setNodeResults([])
            setOccurrences(sortAnchorOccurrences(result.occurrences))
            setSearchedQuery(searchQuery)
            setError('')
          })
        : searchNodes(searchQuery, 20, controller.signal, packageFilter, nodeKinds).then((nodes) => nodes.map((node) => ({ node })))
            .then((results) => {
              if (controller.signal.aborted) return
              setOccurrences([])
              setNodeResults([...results].sort((left, right) => compareNodes(left.node, right.node)))
              setSearchedQuery(searchQuery)
              setError('')
            })
      search.catch((cause) => {
        if (!controller.signal.aborted && (cause as Error).name !== 'AbortError') setError((cause as Error).message)
      })
    }, 250)
    return () => {
      window.clearTimeout(timeout)
      controller.abort()
    }
  }, [query, codeMode, role, contextKey, packageFilter, nodeKinds])

  const confirmSelection = () => {
    onChange([...values, ...pending.filter((node) => !values.some((item) => item.id === node.id))])
    setQuery('')
    clearResults()
  }
  const toggle = (node: GraphNode) => setPending((current) => current.some((item) => item.id === node.id) ? current.filter((item) => item.id !== node.id) : [...current, node])
  const remove = (id: string) => onChange(values.filter((node) => node.id !== id))
  const searchComplete = searchedQuery === query.trim() && query.trim().length >= 2
  const visibleNodeResults = searchComplete ? nodeResults.filter((result) => !values.some((node) => node.id === result.node.id)) : []
  const visibleOccurrences = searchComplete ? occurrences : []
  const hasCandidates = codeMode ? visibleOccurrences.length > 0 : visibleNodeResults.length > 0
  const noCandidates = searchComplete && !hasCandidates && !error
  const hasResults = resultsOpen && (hasCandidates || noCandidates)

  return (
    <div className="node-picker multi-node-picker flow-endpoint-picker">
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
          <input
            role="combobox"
            aria-label={label}
            aria-expanded={hasResults}
            aria-controls={`${role}-flow-endpoint-results`}
            value={query}
            onFocus={() => setResultsOpen(true)}
            onChange={(event) => { setQuery(event.target.value); setError(''); setResultsOpen(true) }}
            placeholder={values.length > 0 ? '' : label}
          />
          {values.length > 0 && (
            <button type="button" className="multi-picker-clear" onClick={() => onChange([])}>
              {t('clearAll')}
            </button>
          )}
        </div>
        <MultiSelectCandidatePopover id={`${role}-flow-endpoint-results`} open={hasResults} selectedCount={pending.length} confirmLabel={t('confirm')} onConfirm={confirmSelection} emptyMessage={noCandidates ? t('noNodeCandidates') : undefined}>
            {codeMode
              ? visibleOccurrences.map((occurrence, occurrenceIndex) => (
                  <div className="flow-anchor-occurrence" key={`${occurrence.pattern_id}-${occurrence.location.file_path}-${occurrence.location.start_line}-${occurrenceIndex}`}>
                    <strong>{occurrence.location.file_path}:{occurrence.location.start_line}</strong>
                    {occurrence.code && <code>{occurrence.code}</code>}
                    {occurrence.candidates.map((candidate) => (
                      <MultiSelectCandidateOption
                        selected={pending.some((node) => node.id === candidate.node.id)}
                        key={`${occurrenceIndex}-${candidate.node.id}`}
                        disabled={values.some((node) => node.id === candidate.node.id)}
                        onToggle={() => toggle(candidate.node)}
                      >
                          <strong>{nodeLabel(candidate.node)}</strong>
                          <span>{labelKind(candidate.node.kind)} · {candidate.kind === 'call_target' ? t('codeAnchorCallTarget') : candidate.relation}</span>
                          {candidate.recommended && <small>{t('codeAnchorRecommended')}</small>}
                      </MultiSelectCandidateOption>
                    ))}
                  </div>
                ))
              : visibleNodeResults
                  .map((result) => (
                    <MultiSelectCandidateOption selected={pending.some((node) => node.id === result.node.id)} onToggle={() => toggle(result.node)} key={result.node.id}>
                        <strong>{nodeLabel(result.node)}</strong>
                        <span>{labelKind(result.node.kind)} · {nodeLocation(result.node, t('unknownLocation'))}</span>
                        {nodeMatchLabel(result.node, t) && <small>{nodeMatchLabel(result.node, t)}</small>}
                    </MultiSelectCandidateOption>
                  ))}
        </MultiSelectCandidatePopover>
      </div>
      <ErrorBanner message={error} />
    </div>
  )
}
