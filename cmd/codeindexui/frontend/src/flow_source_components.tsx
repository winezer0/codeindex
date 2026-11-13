import { useEffect, useState } from 'react'

import { loadSymbol } from './api'
import { Badge, EmptyState, ErrorBanner, Loading } from './components'
import { EdgeConfidence, ResolutionStateBadge } from './edge_confidence'
import { useI18n } from './i18n'
import type { GraphEdge, GraphNode, SymbolDetail } from './features/graph/types'
import { edgeEndpointLabel, nodeLabel } from './utils'

function nodeLocation(node: GraphNode, unknown: string): string {
  const file = node.file_path.trim()
  const line = node.start_line > 0 ? `${node.start_line}${node.end_line && node.end_line !== node.start_line ? `-${node.end_line}` : ''}` : unknown
  if (file) return `${file}:${line}`
  return node.package || unknown
}

// SourceCodePanel loads and displays source for the selected graph node.
export function SourceCodePanel({ node, packageFilter = '' }: { node?: GraphNode; packageFilter?: string }) {
  const { t, labelKind } = useI18n()
  const [detail, setDetail] = useState<SymbolDetail>()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    if (!node) {
      setDetail(undefined)
      return
    }
    setLoading(true)
    setError('')
    const controller = new AbortController()
    loadSymbol(node.id, controller.signal, { includeDataflow: true }, packageFilter)
      .then(setDetail)
      .catch((cause) => {
        if ((cause as Error).name !== 'AbortError') setError((cause as Error).message)
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [node, packageFilter])
  if (!node)
    return (
      <aside className="source-panel">
        <EmptyState title={t('selectPathNode')} detail={t('selectPathNodeHint')} />
      </aside>
    )
  return (
    <aside className="source-panel">
      <div className="source-panel-heading">
        <div>
          <h2>{nodeLabel(node)}</h2>
          <div className="badge-row">
            <Badge>{labelKind(node.kind)}</Badge>
            <Badge>{node.language || t('unknown')}</Badge>
          </div>
        </div>
      </div>
      <ErrorBanner message={error} />
      {loading ? (
        <Loading label={t('loadingSource')} />
      ) : (
        detail && (
          <>
            <dl>
              <dt>{t('file')}</dt>
              <dd>{node.file_path}</dd>
              <dt>{t('lines')}</dt>
              <dd>{node.start_line > 0 ? `${node.start_line}${node.end_line && node.end_line !== node.start_line ? `-${node.end_line}` : ''}` : t('unknownLocation')}</dd>
              {node.signature && (
                <>
                  <dt>{t('signature')}</dt>
                  <dd className="mono">{node.signature}</dd>
                </>
              )}
            </dl>
            <h3>{t('source')}</h3>
            <pre>{detail.code || t('sourceUnavailable')}</pre>
            <Related title={t('callers')} values={detail.callers} edges={detail.caller_edges} direction="caller" />
            <Related title={t('callees')} values={detail.callees} edges={detail.callee_edges} direction="callee" />
            <DataFlow values={detail.dataflow || []} nodes={detail.node ? [detail.node, ...detail.callers, ...detail.callees] : []} />
          </>
        )
      )}
    </aside>
  )
}

// Related renders a bounded list of related graph nodes.
export function Related({
  title,
  values,
  edges = [],
  direction,
  showKind = false,
  showHeading = true,
}: {
  title: string
  values: GraphNode[]
  edges?: GraphEdge[]
  direction?: 'caller' | 'callee'
  showKind?: boolean
  showHeading?: boolean
}) {
  const { t, labelEdge } = useI18n()
  const relations = new Map<string, GraphEdge>()
  for (const edge of edges) {
    const endpoint = direction === 'callee' ? edge.to : edge.from
    if (!relations.has(endpoint)) relations.set(endpoint, edge)
  }
  return (
    <div className="related">
      {showHeading && (
        <h3>
          {title} <span>{values.length}</span>
        </h3>
      )}
      {values.length > 0 &&
        values.slice(0, 20).map((item) => {
          const edge = relations.get(item.id)
          return (
            <div key={item.id}>
              <strong>{nodeLabel(item)}</strong>
              <span>
                {edge ? (
                  <>
                    {labelEdge(edge.kind)} · <EdgeConfidence confidence={edge.confidence} state={edge.state} /> · <ResolutionStateBadge state={edge.state} />
                    {edge.file_path ? ` · ${edge.file_path}${edge.line ? `:${edge.line}` : ''}` : ''}
                  </>
                ) : (
                  <>
                    {showKind ? `${item.kind} · ` : ''}
                    {nodeLocation(item, t('unknownLocation'))}
                  </>
                )}
              </span>
            </div>
          )
        })}
    </div>
  )
}

function DataFlow({ values, nodes, showHeading = true }: { values: SymbolDetail['dataflow']; nodes: GraphNode[]; showHeading?: boolean }) {
  const { t, labelEdge } = useI18n()
  const names = new Map(nodes.map((node) => [node.id, nodeLabel(node)]))
  const endpoint = (id: string) => compactEndpointLabel(names.get(id), id)
  return (
    <div className="related">
      {showHeading && (
        <h3>
          {t('dataFlowLabel')} <span>{values?.length || 0}</span>
        </h3>
      )}
      {values &&
        values.length > 0 &&
        values.slice(0, 20).map((edge, index) => {
          const relation = `${endpoint(edge.from)} → ${endpoint(edge.to)}`
          return (
            <div key={`${edge.from}-${edge.to}-${index}`}>
              <strong title={relation}>{relation}</strong>
              <span>
                {labelEdge(edge.kind)} · <EdgeConfidence confidence={edge.confidence} state={edge.state} /> · <ResolutionStateBadge state={edge.state} />
                {edge.file_path ? ` · ${edge.file_path}${edge.line ? `:${edge.line}` : ''}` : ''}
              </span>
            </div>
          )
        })}
    </div>
  )
}

function compactEndpointLabel(label: string | undefined, id: string): string {
  return label && !label.startsWith('NODE::') && !label.startsWith('UNRS::') ? label : edgeEndpointLabel(id)
}
