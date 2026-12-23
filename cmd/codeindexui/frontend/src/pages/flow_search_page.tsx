import { useEffect, useRef, useState } from 'react'

import { loadSymbol, searchFlow, type FlowPathRetention, type FlowPathSort } from '../api'
import { FlowDepthControl, FlowDiagnostics, FlowPairDiagnostics, FlowPathList } from '../flow_components'
import { FlowEndpointPicker } from '../flow_endpoint_picker'
import { CheckboxFilter, EmptyState, ErrorBanner, Loading } from '../components'
import { GraphDetailsPanel } from '../graph_details'
import type { FlowSearchResponse } from '../features/flow/types'
import type { GraphEdge, GraphNode } from '../features/graph/types'
import { clampFlowDepth, queryNumber, replaceQuery, replaceQueryList } from '../utils'
import { useI18n } from '../i18n'
import { FlowProfiles, PathClassifications, ResolutionStates, type EdgeOrigin, type PathClassification, type ResolutionState } from '../graph_contract'
import { OriginFilter } from '../origin_filter'
import { ResizableDetailLayout } from '../resizable_detail_layout'
import { catalogSelection, useGraphFilterCatalog } from '../graph_filter_catalog'
import { storedFlowBoolean, storedFlowDepth, storedFlowList, storedFlowNodeKinds, storeFlowBoolean, storeFlowDepth, storeFlowList, storeFlowNodeKinds } from '../flow_preferences'

// FlowSearchPage searches explicit graph endpoints and displays call/data paths.
export function FlowSearchPage({ ready, contextKey = '', packageFilter = '', embedded = false }: { ready: boolean; contextKey?: string; packageFilter?: string; embedded?: boolean }) {
  const { t, labelKind } = useI18n()
  const [from, setFrom] = useState<GraphNode[]>([])
  const [to, setTo] = useState<GraphNode[]>([])
  const [codeMode, setCodeMode] = useState(false)
  const [selected, setSelected] = useState<GraphNode>()
  const [selectedEdge, setSelectedEdge] = useState<GraphEdge>()
  const [depth, setDepth] = useState(() => clampFlowDepth(queryNumber('flow_depth', storedFlowDepth())))
  const [origins, setOrigins] = useState<EdgeOrigin[]>(() => storedFlowList('origins') as EdgeOrigin[])
  const [states, setStates] = useState<ResolutionState[]>(() => storedFlowList('states') as ResolutionState[])
  const [classifications, setClassifications] = useState<PathClassification[]>([])
  const [pathSort, setPathSort] = useState<FlowPathSort>('confidence')
  const [pathRetention, setPathRetention] = useState<FlowPathRetention>('semantic_dedup')
  const [nodeKinds, setNodeKinds] = useState<string[]>(() => {
    const values = new URLSearchParams(location.search).getAll('flow_node_kind')
    return values.length > 0 ? values : storedFlowNodeKinds()
  })
  const [data, setData] = useState<FlowSearchResponse>()
  const [includeCallFlow, setIncludeCallFlow] = useState(() => storedFlowBoolean('include-call-flow', true))
  const [includeDataFlow, setIncludeDataFlow] = useState(() => storedFlowBoolean('include-data-flow', true))
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const activeRequest = useRef<AbortController | null>(null)
  const { catalog, error: catalogError } = useGraphFilterCatalog(ready, undefined, packageFilter, contextKey)

  useEffect(() => {
    if (!catalog) return
    const requested = new URLSearchParams(location.search).getAll('flow_node_kind')
    setNodeKinds(catalogSelection(catalog, requested.length > 0 ? requested : storedFlowNodeKinds()))
  }, [catalog])

  useEffect(() => {
    if (!ready || from.length > 0 || to.length > 0) return
    const params = new URLSearchParams(location.search)
    const fromIDs = params.getAll('flow_from_id')
    const toIDs = params.getAll('flow_to_id')
    if (fromIDs.length === 0 && toIDs.length === 0) return
    const controller = new AbortController()
    Promise.all([Promise.all(fromIDs.map((id) => loadSymbol(id, controller.signal, {}, packageFilter))), Promise.all(toIDs.map((id) => loadSymbol(id, controller.signal, {}, packageFilter)))])
      .then(([fromDetails, toDetails]) => {
        setFrom(fromDetails.map((detail) => detail.node))
        setTo(toDetails.map((detail) => detail.node))
      })
      .catch(() => undefined)
    return () => controller.abort()
  }, [ready, from.length, to.length, packageFilter])

  useEffect(() => () => activeRequest.current?.abort(), [])
  useEffect(() => {
    setData(undefined)
    setSelected(undefined)
  }, [contextKey])

  const run = async () => {
    if (!includeCallFlow && !includeDataFlow) {
      setError(t('selectFlowMode'))
      return
    }
    activeRequest.current?.abort()
    const controller = new AbortController()
    activeRequest.current = controller
    setData(undefined)
    setLoading(true)
    setError('')
    try {
      setData(
        await searchFlow(
          {
            from_ids: from.map((node) => node.id),
            to_ids: to.map((node) => node.id),
            depth,
            max_paths: 100,
            include_call_flow: includeCallFlow,
            include_data_flow: includeDataFlow,
            origins,
            states,
            data_classifications: classifications,
            path_sort: pathSort,
            path_retention: pathRetention,
          },
          controller.signal,
          packageFilter,
        ),
      )
    } catch (cause) {
      if ((cause as Error).name !== 'AbortError') setError((cause as Error).message)
    } finally {
      if (!controller.signal.aborted) setLoading(false)
    }
  }


  const updateFrom = (nodes: GraphNode[]) => {
    setFrom(nodes)
    setData(undefined)
    setSelected(undefined)
    setSelectedEdge(undefined)
    replaceQueryList(
      'flow_from_id',
      nodes.map((node) => node.id),
    )
  }
  const updateTo = (nodes: GraphNode[]) => {
    setTo(nodes)
    setData(undefined)
    setSelected(undefined)
    setSelectedEdge(undefined)
    replaceQueryList(
      'flow_to_id',
      nodes.map((node) => node.id),
    )
  }
  const changeNodeKinds = (values: string[]) => {
    setNodeKinds(values)
    storeFlowNodeKinds(values)
    setFrom([])
    setTo([])
    setData(undefined)
    setSelected(undefined)
    setSelectedEdge(undefined)
    replaceQueryList('flow_node_kind', values)
    replaceQuery('flow_from_id')
    replaceQuery('flow_to_id')
  }
  const changeCodeMode = (checked: boolean) => {
    setCodeMode(checked)
    setFrom([])
    setTo([])
    setData(undefined)
    setSelected(undefined)
    setSelectedEdge(undefined)
    replaceQuery('flow_from_id')
    replaceQuery('flow_to_id')
  }

  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('flowSearch').toLowerCase() })} />
  return (
    <section className={embedded ? 'flow-tab-panel' : 'page flow-explorer graph-subpage'}>
      {!embedded && (
        <div className="page-heading">
          <div>
            <h1>{t('flowSearch')}</h1>
            <p>{t('flowSearchDetail')}</p>
          </div>
        </div>
      )}
      <div className="graph-toolbar flow-toolbar">
        <div className="flow-query-row">
          <FlowEndpointPicker contextKey={contextKey} packageFilter={packageFilter} nodeKinds={nodeKinds} label={t('apiSourceCaller')} role="source" codeMode={codeMode} values={from} onChange={updateFrom} />
          <FlowEndpointPicker
            contextKey={contextKey}
            packageFilter={packageFilter}
            nodeKinds={nodeKinds}
            label={t('sinkCalleeOptional')}
            role="sink"
            codeMode={codeMode}
            values={to}
            onChange={updateTo}
          />
          <button type="button" className="primary flow-search-button" onClick={() => void run()} disabled={loading || (from.length === 0 && to.length === 0)}>
            {t('startSearch')}
          </button>
        </div>
        <div className="flow-options-row">
          <label className="check-control">
            <input
              type="checkbox"
              checked={codeMode}
              onChange={(event) => {
                changeCodeMode(event.target.checked)
              }}
            />{' '}
            {t('codeMode')}
          </label>
          <label className="check-control">
            <input
              type="checkbox"
              checked={includeCallFlow}
              onChange={(event) => {
                setIncludeCallFlow(event.target.checked)
                storeFlowBoolean('include-call-flow', event.target.checked)
              }}
            />{' '}
            {t('includeCallFlow')}
          </label>
          <label className="check-control">
            <input
              type="checkbox"
              checked={includeDataFlow}
              onChange={(event) => {
                setIncludeDataFlow(event.target.checked)
                storeFlowBoolean('include-data-flow', event.target.checked)
              }}
            />{' '}
            {t('includeDataFlow')}
          </label>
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
            labelFor={(value) =>
              value === ResolutionStates.Resolved ? t('stateResolved') : value === ResolutionStates.Candidate ? t('stateCandidate') : value === ResolutionStates.Unresolved ? t('stateUnresolved') : value
            }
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
              replaceQuery('flow_depth', value)
            }}
          />
          <CheckboxFilter
            label={t('dataFlowClassificationFilter')}
            options={[PathClassifications.Verified, PathClassifications.Candidate]}
            selected={classifications}
            labelFor={(value) => value === PathClassifications.Verified ? t('flowClassificationVerified') : t('flowClassificationCandidate')}
            defaultValues={[]}
            onChange={(values) => setClassifications(values as PathClassification[])}
          />
        </div>
      </div>
      <ErrorBanner message={error || catalogError} onDismiss={() => setError('')} />
      {loading && <Loading label={t('searchingFlow')} />}
      <ResizableDetailLayout
        className="flow-explorer-grid"
        main={
          <div>
            {data && (
              <>
                <FlowDiagnostics queries={data.diagnostics} pathCounts={data.path_counts} callPathCounts={data.call_path_counts} />
                <FlowPairDiagnostics pairs={data.pairs} />
              </>
            )}
            {data && (
              <>
                {data.include_call_flow !== false && <FlowPathList
                  title={t('callPaths')}
                  flowType={t('callFlow')}
                  evidenceKind="call"
                  searchIncomplete={data.diagnostics?.find((query) => query.profile === FlowProfiles.Call)?.truncation.truncated}
                  coverageLimited={data.diagnostics?.find((query) => query.profile === FlowProfiles.Call)?.coverage_limited}
                  paths={data.paths}
                  onSelect={(node) => {
                    setSelected(node)
                    setSelectedEdge(undefined)
                  }}
                  onSelectEdge={(edge) => {
                    setSelected(undefined)
                    setSelectedEdge(edge)
                  }}
                />}
                {data.include_data_flow !== false && (
                  <FlowPathList
                    title={t('dataFlowPaths')}
                    flowType={t('dataFlow')}
                    evidenceKind="data"
                    searchIncomplete={data.diagnostics?.find((query) => query.profile === FlowProfiles.Taint)?.truncation.truncated}
                    coverageLimited={data.diagnostics?.find((query) => query.profile === FlowProfiles.Taint)?.coverage_limited}
                    paths={data.data_paths || []}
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
              </>
            )}
          </div>
        }
        detail={<GraphDetailsPanel node={selected} edge={selectedEdge} packageFilter={packageFilter} />}
      />
    </section>
  )
}
