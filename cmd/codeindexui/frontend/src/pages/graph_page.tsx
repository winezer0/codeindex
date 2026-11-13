import cytoscape, { type Core, type LayoutOptions } from 'cytoscape'
import { Focus, RotateCcw, Search } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'

import { loadGraph, loadGraphFilterCatalog, loadSourceSinkGraph, loadSymbol } from '../api'
import { CheckboxFilter, EmptyState, ErrorBanner, IconButton, Loading } from '../components'
import { confidenceClass, edgeConfidenceLabel } from '../edge_confidence'
import { ResolutionStates } from '../graph_contract'
import type { GraphEdge, GraphResponse, SourceSinkGraphResponse, SymbolDetail } from '../features/graph/types'
import { nodeLabel } from '../utils'
import { useI18n } from '../i18n'
import { GraphDetailsPanel } from '../graph_details'
import { defaultFilterSelection, preferredEdgeKinds, preferredNodeKinds } from '../filter_defaults'
import { ResizableDetailLayout } from '../resizable_detail_layout'
import { graphPositionScopeKey, graphPositionTopologyKey, hasCompleteGraphPositions, initialGraphPositions, readGraphPositions, writeGraphPositions } from '../graph_positions'
import { graphNodeClassNames } from '../graph_sink_keywords'
export { EdgeDetail, UnresolvedDetail } from '../graph_details'


const colors: Record<string, string> = {
  function: '#d97706', method: '#ea580c', type: '#7c3aed', interface: '#9333ea',
  variable: '#059669', constant: '#0f766e', file: '#64748b', contract: '#be123c',
}
const legendNodeKinds = Object.keys(colors)

// graphEdgeElements converts every query edge into a Cytoscape display edge.
export function graphEdgeElements(graph: GraphResponse, relationLabel: (kind: string) => string, unknown: string) {
  return graph.edges.map((edge, index) => ({
    data: { id: `e-${index}`, edgeIndex: index, source: edge.from, target: edge.to, label: edgeConfidenceLabel(edge, relationLabel(edge.kind), unknown), kind: edge.kind },
	classes: [confidenceClass(edge.confidence), edge.state === ResolutionStates.Unresolved ? 'unresolved-edge' : edge.state === ResolutionStates.Candidate ? 'candidate-edge' : ''].filter(Boolean).join(' '),
  }))
}

// registerGraphSelection wires node and edge selection to application callbacks.
export function registerGraphSelection(cy: Core, graph: GraphResponse, onNode: (id: string) => void, onEdge: (edge: GraphEdge) => void, onUnresolved?: (id: string, edges: GraphEdge[]) => void) {
  cy.on('tap', 'node', (event) => {
    const node = graph.nodes.find((item) => item.id === event.target.id())
    if (node?.view_only) {
      onUnresolved?.(node.id, graph.edges.filter((edge) => edge.to === node.id))
      return
    }
    onNode(event.target.id())
  })
  cy.on('tap', 'edge', (event) => {
    const edge = graph.edges[Number(event.target.data('edgeIndex'))]
    if (edge) onEdge(edge)
  })
}

// GraphPage renders the interactive project graph and its selected evidence.
export function GraphPage({ ready, contextKey = '', packageFilter = '' }: { ready: boolean; contextKey?: string; packageFilter?: string }) {
  const { t, labelEdge, labelKind } = useI18n()
  const container = useRef<HTMLDivElement>(null)
  const instance = useRef<Core | null>(null)
  const positionSaver = useRef<(() => void) | null>(null)
  const positionResetter = useRef<(() => void) | null>(null)
  const restoreBaselineOnNextGraph = useRef(false)
  const detailRequest = useRef<AbortController | null>(null)
  const [graph, setGraph] = useState<GraphResponse | SourceSinkGraphResponse>()
  const [detail, setDetail] = useState<SymbolDetail>()
  const [selectedEdge, setSelectedEdge] = useState<GraphEdge>()
  const [selectedUnresolved, setSelectedUnresolved] = useState<{ id: string; edges: GraphEdge[] }>()
  const [query, setQuery] = useState('')
  const [layout, setLayout] = useState('cose')
  const [customRootKind, setCustomRootKind] = useState('contract')
  const [filterCatalog, setFilterCatalog] = useState<{ node_kinds: string[]; edge_kinds: string[] }>()
  const [nodeKinds, setNodeKinds] = useState<string[]>([])
  const [edgeKinds, setEdgeKinds] = useState<string[]>([])
  const [otherOptions, setOtherOptions] = useState<string[]>([])
  const [selectedNodeID, setSelectedNodeID] = useState('')
  const [sourceNodeIDs, setSourceNodeIDs] = useState<string[]>([])
  const [sinkNodeIDs, setSinkNodeIDs] = useState<string[]>([])
  const [sourceSinkFiltered, setSourceSinkFiltered] = useState(false)
  const [graphRefreshKey, setGraphRefreshKey] = useState(0)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const customRootKinds = Array.from(new Set([...(filterCatalog?.node_kinds || []), ...(graph?.nodes || []).map((node) => node.kind)]))
  const effectiveCustomRootKind = customRootKinds.includes(customRootKind) ? customRootKind : customRootKinds[0] || 'contract'
  const resetGraphView = () => {
    restoreBaselineOnNextGraph.current = true
    positionResetter.current?.()
    setNodeKinds(defaultFilterSelection(filterCatalog?.node_kinds || [], preferredNodeKinds))
    setEdgeKinds(defaultFilterSelection(filterCatalog?.edge_kinds || [], preferredEdgeKinds))
    setOtherOptions([])
    setQuery('')
    setSourceNodeIDs([])
    setSinkNodeIDs([])
    setSourceSinkFiltered(false)
    setGraphRefreshKey((value) => value + 1)
  }

  useEffect(() => {
    if (!ready) return
    const controller = new AbortController()
    setFilterCatalog(undefined)
    setCustomRootKind('contract')
    setSelectedNodeID('')
    setSourceNodeIDs([])
    setSinkNodeIDs([])
    setSourceSinkFiltered(false)
    loadGraphFilterCatalog(undefined, packageFilter, controller.signal).then((catalog) => {
      setFilterCatalog(catalog)
      setNodeKinds(defaultFilterSelection(catalog.node_kinds, preferredNodeKinds))
      setEdgeKinds(defaultFilterSelection(catalog.edge_kinds, preferredEdgeKinds))
    }).catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
    return () => controller.abort()
  }, [ready, contextKey, packageFilter])

  useEffect(() => {
    if (!ready || !filterCatalog) return
    setLoading(true)
    setDetail(undefined)
    setSelectedEdge(undefined)
    setSelectedUnresolved(undefined)
    const controller = new AbortController()
    setError('')
    const filters = { nodeKinds, edgeKinds, includeUNRS: otherOptions.includes('unrs'), includeIsolated: otherOptions.includes('isolated') }
    const load = sourceSinkFiltered && (sourceNodeIDs.length > 0 || sinkNodeIDs.length > 0) ? loadSourceSinkGraph(sourceNodeIDs, sinkNodeIDs, 400, controller.signal, filters, packageFilter) : loadGraph(400, controller.signal, query, filters, packageFilter)
    const timer = window.setTimeout(() => load.then(setGraph).catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) }).finally(() => { if (!controller.signal.aborted) setLoading(false) }), 250)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [ready, contextKey, packageFilter, filterCatalog, query, nodeKinds, edgeKinds, otherOptions, sourceSinkFiltered, sourceNodeIDs, sinkNodeIDs, graphRefreshKey])

  useEffect(() => {
    if (!container.current || !graph) return
    positionSaver.current?.()
    instance.current?.destroy()
    const positionKey = graphPositionScopeKey(contextKey, packageFilter)
    const nodeIDs = graph.nodes.map((node) => node.id)
    const topologyKey = graphPositionTopologyKey(nodeIDs, graph.edges.map((edge) => `${edge.from}>${edge.to}:${edge.kind}`))
    const baselineKey = `${positionKey}|${topologyKey}`
    const savedPositions = readGraphPositions(positionKey)
    const baselinePositions = readGraphPositions(baselineKey, 'baseline')
    const initialPositions = initialGraphPositions(nodeIDs)
    const canRestoreCurrent = hasCompleteGraphPositions(nodeIDs, savedPositions)
    const canRestoreBaseline = hasCompleteGraphPositions(nodeIDs, baselinePositions)
    const shouldRestoreBaseline = restoreBaselineOnNextGraph.current
    const canRestorePreset = shouldRestoreBaseline ? canRestoreBaseline : canRestoreCurrent || canRestoreBaseline
    const restorePositions = shouldRestoreBaseline ? baselinePositions : canRestoreCurrent ? savedPositions : baselinePositions
    const cy = cytoscape({
      container: container.current,
      elements: [
        ...graph.nodes.map((node) => ({ data: { id: node.id, label: nodeLabel(node), kind: node.kind }, position: restorePositions.get(node.id) || initialPositions.get(node.id), classes: graphNodeClassNames(node).join(' ') })),
        ...graphEdgeElements(graph, labelEdge, t('unknown')),
      ],
      style: [
        { selector: 'node', style: { label: 'data(label)', color: '#29343b', 'font-size': 10, 'text-valign': 'bottom', 'text-margin-y': 7, 'background-color': '#64748b', width: 22, height: 22 } },
        ...Object.entries(colors).map(([kind, color]) => ({ selector: `node[kind = "${kind}"]`, style: { 'background-color': color } })),
        { selector: '.potential-sink-node', style: { 'background-color': '#dc2626', 'border-width': 3, 'border-color': '#991b1b' } },
        { selector: 'edge', style: { width: 1.2, label: 'data(label)', 'font-size': 8, 'text-rotation': 'autorotate', 'text-margin-y': -8, 'line-color': '#a9b8bf', 'target-arrow-color': '#a9b8bf', 'target-arrow-shape': 'triangle', 'curve-style': 'bezier', opacity: 0.7 } },
        { selector: '.confidence-high', style: { 'line-color': '#2563eb', 'target-arrow-color': '#2563eb' } },
        { selector: '.confidence-medium', style: { 'line-color': '#d97706', 'target-arrow-color': '#d97706' } },
        { selector: '.confidence-low', style: { 'line-color': '#dc2626', 'target-arrow-color': '#dc2626' } },
        { selector: '.confidence-unknown', style: { 'line-color': '#94a3b8', 'target-arrow-color': '#94a3b8' } },
        { selector: '.unresolved-boundary', style: { shape: 'diamond', label: 'data(label)', 'background-color': '#a21caf', color: '#701a75', 'border-width': 2, 'border-color': '#f0abfc', width: 28, height: 28 } },
        { selector: '.unresolved-edge', style: { 'line-style': 'dashed', opacity: 0.85 } },
		{ selector: '.candidate-edge', style: { 'line-style': 'dotted', opacity: 0.85 } },
        { selector: '.graph-source-node, .graph-sink-node', style: { color: '#dc2626', 'font-weight': 'bold' } },
        { selector: 'edge:selected', style: { width: 2.5, 'line-color': '#087e8b', 'target-arrow-color': '#087e8b', opacity: 1 } },
        { selector: '.dimmed', style: { opacity: 0.1 } },
        { selector: ':selected', style: { 'border-width': 3, 'border-color': '#087e8b' } },
      ],
      layout: { name: 'preset', animate: false, fit: false },
    })
    const savePositions = () => writeGraphPositions(positionKey, cy)
    const restoreBaseline = () => {
      const baseline = readGraphPositions(baselineKey, 'baseline')
      if (!hasCompleteGraphPositions(nodeIDs, baseline)) return
      cy.nodes().forEach((node) => {
        const position = baseline.get(node.id())
        if (position) node.position(position)
      })
      cy.fit(undefined, 30)
      savePositions()
    }
    positionSaver.current = savePositions
    positionResetter.current = restoreBaseline
    cy.on('layoutstop', savePositions)
    cy.on('dragfree', 'node', savePositions)
    registerGraphSelection(cy, graph, (nodeID) => {
      setSelectedNodeID(nodeID)
      setSelectedEdge(undefined)
      setSelectedUnresolved(undefined)
      detailRequest.current?.abort()
      detailRequest.current = new AbortController()
      loadSymbol(nodeID, detailRequest.current.signal, { includeDataflow: true }, packageFilter).then(setDetail).catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
    }, (edge) => {
      setDetail(undefined)
      setSelectedUnresolved(undefined)
      setSelectedEdge(edge)
    }, (id, edges) => {
      setSelectedNodeID(id)
      detailRequest.current?.abort()
      setDetail(undefined)
      setSelectedEdge(undefined)
      setSelectedUnresolved({ id, edges })
    })
    instance.current = cy
    if (canRestorePreset) {
      cy.fit(undefined, 30)
      if (!canRestoreBaseline) writeGraphPositions(baselineKey, cy, 'baseline')
    }
    else {
      cy.layout(layoutOptions(layout, hasRootNodes(graph.nodes, effectiveCustomRootKind) ? effectiveCustomRootKind : undefined)).run()
      savePositions()
      writeGraphPositions(baselineKey, cy, 'baseline')
    }
    restoreBaselineOnNextGraph.current = false
    return () => {
      savePositions()
      if (positionSaver.current === savePositions) positionSaver.current = null
      if (positionResetter.current === restoreBaseline) positionResetter.current = null
      detailRequest.current?.abort()
      cy.destroy()
      instance.current = null
    }
  }, [graph, contextKey, packageFilter])

  useEffect(() => {
    const cy = instance.current
    if (!cy) return
    cy.nodes().forEach((node) => {
      node.removeClass('graph-source-node graph-sink-node')
      if (sourceNodeIDs.includes(node.id())) node.addClass('graph-source-node')
      if (sinkNodeIDs.includes(node.id())) node.addClass('graph-sink-node')
    })
  }, [sourceNodeIDs, sinkNodeIDs, graph])

  useEffect(() => {
    const cy = instance.current
    if (!cy || !graph) return
    cy.edges().forEach((edge) => {
      const item = graph.edges[Number(edge.data('edgeIndex'))]
      if (item) edge.data('label', edgeConfidenceLabel(item, labelEdge(item.kind), t('unknown')))
    })
  }, [graph, labelEdge, t])

  useEffect(() => {
    const cy = instance.current
    if (!cy) return
    cy.elements().removeClass('dimmed')
    if (!query.trim()) return
    const needle = query.toLowerCase()
    cy.nodes().forEach((node) => { if (!String(node.data('label')).toLowerCase().includes(needle)) node.addClass('dimmed') })
  }, [query])

  useEffect(() => {
    const cy = instance.current
    if (!cy) return
    const savePositions = graph ? () => writeGraphPositions(graphPositionScopeKey(contextKey, packageFilter), cy) : undefined
    if (savePositions) cy.one('layoutstop', savePositions)
    cy.layout(layoutOptions(layout, cy.nodes().some((node) => node.data('kind') === effectiveCustomRootKind) ? effectiveCustomRootKind : undefined)).run()
    savePositions?.()
  }, [layout])

  useEffect(() => {
    if (layout !== 'custom') return
    const cy = instance.current
    if (!cy) return
    const rootKind = cy.nodes().some((node) => node.data('kind') === effectiveCustomRootKind) ? effectiveCustomRootKind : undefined
    if (graph) cy.one('layoutstop', () => writeGraphPositions(graphPositionScopeKey(contextKey, packageFilter), cy))
    cy.layout(layoutOptions(layout, rootKind, false)).run()
    cy.center()
  }, [effectiveCustomRootKind])

  if (!ready) return <EmptyState title={t('noProject')} detail={t('loadBefore', { action: t('graph').toLowerCase() })} />

  return <section className="page-shell page-no-tabs graph-page">
    <div className="page-heading page-header"><div><h1>{t('graph')}</h1><p>{t('graphPageHint')}</p></div></div>
    <div className="graph-toolbar page-toolbar">
      <label className="search-field"><Search size={16} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('searchNodes')} /></label>
      <CheckboxFilter label={t('nodeTypeFilter')} options={filterCatalog?.node_kinds || []} selected={nodeKinds} labelFor={labelKind} defaultValues={defaultFilterSelection(filterCatalog?.node_kinds || [], preferredNodeKinds)} onChange={setNodeKinds} />
      <CheckboxFilter label={t('edgeTypeFilter')} options={filterCatalog?.edge_kinds || []} selected={edgeKinds} labelFor={labelEdge} defaultValues={defaultFilterSelection(filterCatalog?.edge_kinds || [], preferredEdgeKinds)} onChange={setEdgeKinds} />
      <CheckboxFilter label={t('otherOptions')} options={otherOptionValues} selected={otherOptions} labelFor={(value) => value === 'unrs' ? t('showUnrs') : t('showIsolated')} defaultValues={[]} onChange={setOtherOptions} />
      <select value={layout} onChange={(event) => setLayout(event.target.value)} aria-label={t('graphLayout')}><option value="cose">{t('forceDirected')}</option><option value="custom">{t('custom')}</option><option value="grid">{t('grid')}</option><option value="circle">{t('circle')}</option><option value="breadthfirst">{t('hierarchy')}</option><option value="concentric">{t('concentric')}</option></select>
      {layout === 'custom' && customRootKinds.length ? <label className="graph-layout-root"><select value={effectiveCustomRootKind} onChange={(event) => setCustomRootKind(event.target.value)} aria-label={t('customRootKind')}>{customRootKinds.map((kind) => <option key={kind} value={kind}>{labelKind(kind)}</option>)}</select></label> : null}
      <IconButton icon={Focus} label={t('fitGraph')} onClick={() => instance.current?.fit(undefined, 30)} />
      <IconButton icon={RotateCcw} label={t('resetGraph')} onClick={resetGraphView} disabled={!filterCatalog} />
      <button type="button" className="graph-role-button" disabled={!selectedNodeID} onClick={() => { setSourceSinkFiltered(false); setSourceNodeIDs((ids) => ids.includes(selectedNodeID) ? ids : [...ids, selectedNodeID]); setSinkNodeIDs((ids) => ids.filter((id) => id !== selectedNodeID)) }}>{t('setSource')}{sourceNodeIDs.length ? ` ✓${sourceNodeIDs.length}` : ''}</button>
      <button type="button" className="graph-role-button" disabled={!selectedNodeID} onClick={() => { setSourceSinkFiltered(false); setSinkNodeIDs((ids) => ids.includes(selectedNodeID) ? ids : [...ids, selectedNodeID]); setSourceNodeIDs((ids) => ids.filter((id) => id !== selectedNodeID)) }}>{t('setSink')}{sinkNodeIDs.length ? ` ✓${sinkNodeIDs.length}` : ''}</button>
      <button type="button" className="graph-role-clear" disabled={!sourceNodeIDs.length} onClick={() => { setSourceSinkFiltered(false); setSourceNodeIDs([]) }}>{t('clearSource')}</button>
      <button type="button" className="graph-role-clear" disabled={!sinkNodeIDs.length} onClick={() => { setSourceSinkFiltered(false); setSinkNodeIDs([]) }}>{t('clearSink')}</button>
      {(sourceNodeIDs.length || sinkNodeIDs.length) > 0 && <span className="graph-role-summary">{t('sourceSinkSelection', { sources: sourceNodeIDs.length, sinks: sinkNodeIDs.length })}</span>}
      {sourceSinkFiltered && graph && 'paths' in graph && <span className="graph-role-summary">{t('sourceSinkResult', { paths: graph.path_count, unreachable: graph.unreachable ? 1 : 0 })}</span>}
      <button type="button" className="graph-source-sink-filter" disabled={!sourceNodeIDs.length && !sinkNodeIDs.length} onClick={() => setSourceSinkFiltered(true)}>{t('filterSourceSink')}</button>
      <button type="button" className="graph-full-reset" disabled={!sourceSinkFiltered} onClick={() => setSourceSinkFiltered(false)}>{t('showFullGraph')}</button>
    </div>
    <GraphLegend graph={graph} />
    <ErrorBanner message={error} />
    <ResizableDetailLayout className="graph-workspace" main={<div className="graph-canvas" ref={container}>{loading && <Loading label={t('loadingGraph')} />}</div>} detail={selectedEdge ? <GraphDetailsPanel edge={selectedEdge} packageFilter={packageFilter} /> : selectedUnresolved ? <GraphDetailsPanel unresolved={selectedUnresolved} packageFilter={packageFilter} onCandidate={(candidateID) => {
        setSelectedUnresolved(undefined)
        setSelectedEdge(undefined)
        detailRequest.current?.abort()
        detailRequest.current = new AbortController()
          loadSymbol(candidateID, detailRequest.current.signal, { includeDataflow: true }, packageFilter).then(setDetail).catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
      }} /> : <GraphDetailsPanel detail={detail} packageFilter={packageFilter} />} />
  </section>
}

export function GraphLegend({ graph }: { graph?: GraphResponse | SourceSinkGraphResponse }) {
  const { t, labelKind } = useI18n()
  return <div className="graph-legend" aria-label={t('graphLegend')}>
    <span className="legend-title">{t('graphLegend')}</span>
    <span className="graph-legend-help">
      <button type="button" className="graph-legend-trigger" aria-label={t('graphLegendHint')} aria-describedby="graph-legend-tooltip">?</button>
      <span id="graph-legend-tooltip" className="graph-legend-tooltip" role="tooltip">
        {legendNodeKinds.map((kind) => <span className="legend-item" key={kind}><i className="legend-node" style={{ backgroundColor: colors[kind] }} />{labelKind(kind)}</span>)}
        <span className="legend-divider" />
        <span className="legend-item"><i className="legend-node-unresolved" />{t('legendUnresolvedNode')}</span>
        <span className="legend-divider" />
        <span className="legend-item"><i className="legend-node" style={{ backgroundColor: '#dc2626', borderColor: '#991b1b' }} />{t('legendPotentialSink')}</span>
        <span className="legend-divider" />
        <span className="legend-item"><i className="legend-line confidence-high" />{t('legendConfidenceHigh')}</span>
        <span className="legend-item"><i className="legend-line confidence-medium" />{t('legendConfidenceMedium')}</span>
        <span className="legend-item"><i className="legend-line confidence-low" />{t('legendConfidenceLow')}</span>
        <span className="legend-item"><i className="legend-line confidence-unknown" />{t('legendConfidenceUnknown')}</span>
        <span className="legend-divider" />
        <span className="legend-item"><i className="legend-line legend-solid" />{t('legendConfirmedEdge')}</span>
        <span className="legend-item"><i className="legend-line legend-dotted" />{t('legendPotentialEdge')}</span>
        <span className="legend-item"><i className="legend-line legend-dashed" />{t('legendUnresolvedEdge')}</span>
      </span>
    </span>
    <span className="graph-count">{graph ? t('graphCount', { nodes: graph.nodes.length, edges: graph.edges.length, limited: graph.truncated ? t('limited') : '' }) : ''}</span>
  </div>
}

export function hasRootNodes(nodes: Array<{ kind: string }>, rootKind: string): boolean {
  return Boolean(rootKind) && nodes.some((node) => node.kind === rootKind)
}

export function layoutOptions(name: string, rootKind?: string, fit = true): LayoutOptions {
  const cytoscapeLayout = name === 'custom' ? 'breadthfirst' : name
  if (cytoscapeLayout === 'cose') return { name: cytoscapeLayout, animate: false, fit, padding: 30, randomize: false }
  if (name === 'custom') return { name: cytoscapeLayout, animate: false, fit, padding: 30, spacingFactor: 1, ...(rootKind ? { roots: `node[kind = "${rootKind}"]` } : {}) } as LayoutOptions
  return { name: cytoscapeLayout, animate: false, fit, padding: 30 } as LayoutOptions
}

const otherOptionValues = ['unrs', 'isolated']

