import { useEffect, useState } from 'react'

import { loadCallTree, loadSymbol, type FlowPathRetention, type FlowPathSort } from '../api'
import { FlowDepthControl, FlowDiagnostics, FlowPathList, MultiNodePicker } from '../flow_components'
import { CheckboxFilter, EmptyState, ErrorBanner, Loading } from '../components'
import { GraphDetailsPanel } from '../graph_details'
import type { FlowResult } from '../features/flow/types'
import type { GraphEdge, GraphNode } from '../features/graph/types'
import { clampFlowDepth, queryNumber, replaceQuery, replaceQueryList } from '../utils'
import { useI18n } from '../i18n'
import { FlowProfiles, ResolutionStates, type EdgeOrigin, type ResolutionState } from '../graph_contract'
import { OriginFilter } from '../origin_filter'
import { ResizableDetailLayout } from '../resizable_detail_layout'
import { catalogSelection, useGraphFilterCatalog } from '../graph_filter_catalog'
import { storedFlowDepth, storedFlowList, storedFlowNodeKinds, storeFlowDepth, storeFlowList, storeFlowNodeKinds } from '../flow_preferences'

// CallTreeSearchPanel displays bounded caller or callee paths for a selected node.
export function CallTreeSearchPanel({
  title,
  ready,
  direction,
  contextKey = '',
  packageFilter = '',
  embedded = false,
}: {
  title: string
  ready: boolean
  direction: 'callers' | 'callees'
  contextKey?: string
  packageFilter?: string
  embedded?: boolean
}) {
  const { t, labelKind } = useI18n()
  const rootQueryKey = direction === 'callers' ? 'flow_caller_root_id' : 'flow_callee_root_id'
  const [roots, setRoots] = useState<GraphNode[]>([])
  const [draftRoots, setDraftRoots] = useState<GraphNode[]>([])
  const [data, setData] = useState<FlowResult>()
  const [selected, setSelected] = useState<GraphNode>()
  const [selectedEdge, setSelectedEdge] = useState<GraphEdge>()
  const initialDepth = clampFlowDepth(queryNumber('flow_depth', storedFlowDepth()))
  const initialOrigins = storedFlowList('origins') as EdgeOrigin[]
  const initialStates = storedFlowList('states') as ResolutionState[]
  const [depth, setDepth] = useState(initialDepth)
  const [origins, setOrigins] = useState<EdgeOrigin[]>(initialOrigins)
  const [states, setStates] = useState<ResolutionState[]>(initialStates)
  const [activeDepth, setActiveDepth] = useState(initialDepth)
  const [activeOrigins, setActiveOrigins] = useState<EdgeOrigin[]>(initialOrigins)
  const [activeStates, setActiveStates] = useState<ResolutionState[]>(initialStates)
  const [pathSort, setPathSort] = useState<FlowPathSort>('confidence')
  const [activePathSort, setActivePathSort] = useState<FlowPathSort>('confidence')
  const [pathRetention, setPathRetention] = useState<FlowPathRetention>('semantic_dedup')
  const [activePathRetention, setActivePathRetention] = useState<FlowPathRetention>('semantic_dedup')
  const [nodeKinds, setNodeKinds] = useState<string[]>(() => {
    const values = new URLSearchParams(location.search).getAll('flow_node_kind')
    return values.length > 0 ? values : storedFlowNodeKinds()
  })
  const [loading, setLoading] = useState(false)
  const [searchRevision, setSearchRevision] = useState(0)
  const [error, setError] = useState('')
  const { catalog, error: catalogError } = useGraphFilterCatalog(ready, undefined, packageFilter, contextKey)

  useEffect(() => {
    if (!catalog) return
    const requested = new URLSearchParams(location.search).getAll('flow_node_kind')
    setNodeKinds(catalogSelection(catalog, requested.length > 0 ? requested : storedFlowNodeKinds()))
  }, [catalog])

  useEffect(() => {
    if (!ready || roots.length === 0) {
      setData(undefined)
      return
    }
    setLoading(true)
    setError('')
    const controller = new AbortController()
    loadCallTree(
      direction,
      roots.map((root) => root.id),
      activeDepth,
      500,
      controller.signal,
      {
        origins: activeOrigins,
        states: activeStates,
      },
      packageFilter,
      activePathSort,
      activePathRetention,
    )
      .then(setData)
      .catch((cause) => {
        if ((cause as Error).name !== 'AbortError') setError((cause as Error).message)
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [ready, roots, direction, activeDepth, activeOrigins, activeStates, activePathSort, activePathRetention, contextKey, packageFilter, searchRevision])

  useEffect(() => {
    if (!ready || roots.length > 0 || draftRoots.length > 0) return
    const ids = new URLSearchParams(location.search).getAll(rootQueryKey)
    if (ids.length === 0) return
    const controller = new AbortController()
    Promise.all(ids.map(async (id) => {
      return loadSymbol(id, controller.signal, {}, packageFilter)
    }))
      .then((details) => {
        if (controller.signal.aborted) return
        const nodes = details.flatMap((detail) => detail ? [detail.node] : [])
        if (nodes.length !== ids.length) replaceQueryList(rootQueryKey, nodes.map((node) => node.id))
        setDraftRoots(nodes)
      })
      .catch(() => undefined)
    return () => controller.abort()
  }, [ready, roots.length, draftRoots.length, packageFilter, rootQueryKey, direction])

  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: title.toLowerCase() })} />

  const setRootSelection = (nodes: GraphNode[]) => {
    setDraftRoots(nodes)
    setError('')
  }
  const runSearch = () => {
    if (draftRoots.length === 0) {
      setRoots([])
      setData(undefined)
      setSelected(undefined)
      setSelectedEdge(undefined)
      replaceQuery(rootQueryKey)
      return
    }
    setActiveDepth(depth)
    setActiveOrigins(origins)
    setActiveStates(states)
    setActivePathSort(pathSort)
    setActivePathRetention(pathRetention)
    setRoots(draftRoots)
    // Each submission must reload even when the committed criteria are unchanged.
    setSearchRevision((revision) => revision + 1)
    setData(undefined)
    setSelected(undefined)
    setSelectedEdge(undefined)
    replaceQuery('flow_depth', depth)
    replaceQueryList(
      rootQueryKey,
      draftRoots.map((node) => node.id),
    )
  }
  const changeNodeKinds = (values: string[]) => {
    setNodeKinds(values)
    storeFlowNodeKinds(values)
    setRoots([])
    setDraftRoots([])
    setData(undefined)
    setSelected(undefined)
    setSelectedEdge(undefined)
    replaceQueryList('flow_node_kind', values)
    replaceQuery(rootQueryKey)
  }

  return (
    <section className={embedded ? 'flow-tab-panel' : 'page flow-explorer'}>
      {!embedded && (
        <div className="page-heading">
          <div>
            <h1>{title}</h1>
            <p>{direction === 'callers' ? t('traceCallers') : t('traceCallees')}</p>
          </div>
        </div>
      )}
      <div className="graph-toolbar flow-toolbar">
        <div className="flow-query-row flow-query-row-single">
          <MultiNodePicker
            contextKey={contextKey}
            packageFilter={packageFilter}
            nodeKinds={nodeKinds}
            label={t('searchSinkFunction')}
            values={draftRoots}
            onChange={setRootSelection}
          />
          <label className="flow-result-sort flow-result-sort-separated">
            <span>{t('pathFilter')}:</span>
            <select value={pathRetention} onChange={(event) => setPathRetention(event.target.value as FlowPathRetention)}>
              <option value="semantic_dedup">{t('retentionSemanticDedup')}</option>
              <option value="highest_confidence">{t('retentionHighestConfidence')}</option>
              <option value="covered_path_dedup">{t('retentionCoveredPathDedup')}</option>
              <option value="node_edge_dedup">{t('retentionNodeEdgeDedup')}</option>
            </select>
          </label>
          <label className="flow-result-sort flow-result-sort-separated">
            <span>{t('resultSort')}:</span>
            <select value={pathSort} onChange={(event) => setPathSort(event.target.value as FlowPathSort)}>
              <option value="confidence">{t('sortConfidence')}</option>
              <option value="shortest">{t('sortShortest')}</option>
              <option value="longest">{t('sortLongest')}</option>
              <option value="original">{t('sortOriginal')}</option>
            </select>
          </label>
          <button type="button" className="primary flow-search-button" onClick={runSearch} disabled={loading || draftRoots.length === 0}>
            {t('startSearch')}
          </button>
        </div>
        <div className="flow-options-row">
          <CheckboxFilter
            label={t('nodeTypeFilter')}
            options={catalog?.node_kinds || []}
            selected={nodeKinds}
            labelFor={labelKind}
            defaultValues={catalog ? catalogSelection(catalog, []) : []}
            onChange={changeNodeKinds}
          />
          <OriginFilter
            label={t('allowedOrigins')}
            value={origins}
            onChange={(values) => {
              setOrigins(values)
              storeFlowList('origins', values)
            }}
          />
          <CheckboxFilter
            label={t('state')}
            options={[ResolutionStates.Resolved, ResolutionStates.Candidate, ResolutionStates.Unresolved]}
            selected={states}
            labelFor={(value) => (value === ResolutionStates.Resolved ? t('stateResolved') : value === ResolutionStates.Candidate ? t('stateCandidate') : t('stateUnresolved'))}
            onChange={(values) => {
              setStates(values as ResolutionState[])
              storeFlowList('states', values)
            }}
          />
          <FlowDepthControl
            value={depth}
            onChange={(value) => {
              setDepth(value)
              storeFlowDepth(value)
            }}
          />
        </div>
      </div>
      <ErrorBanner message={error || catalogError} />
      {loading && <Loading label={t('loadingFlow', { title: title.toLowerCase() })} />}
      <ResizableDetailLayout
        className="flow-explorer-grid"
        main={
          <div>
            {data && <FlowDiagnostics queries={[{ profile: FlowProfiles.Call, truncation: data.truncation, coverage_limited: data.coverage_limited, lower_bound: data.lower_bound, gaps: data.gaps, gap_evidence: data.gap_evidence, full_value_flow_status: data.full_value_flow_status }]} callPathCounts={data.call_path_counts} />}
            {data && (
              <FlowPathList
                title={t('callPaths')}
                flowType={t('callFlow')}
                evidenceKind="call"
                searchIncomplete={data.truncation?.truncated}
                coverageLimited={data.coverage_limited}
                paths={data.paths}
                onSelect={(node) => {
                  setSelected(node)
                  setSelectedEdge(undefined)
                }}
                onSelectEdge={(edge) => {
                  setSelected(undefined)
                  setSelectedEdge(edge)
                }}
              />
            )}
          </div>
        }
        detail={<GraphDetailsPanel node={selected} edge={selectedEdge} packageFilter={packageFilter} />}
      />
    </section>
  )
}
