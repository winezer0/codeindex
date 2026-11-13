import { EdgeConfidence, ResolutionStateBadge } from './edge_confidence'
import { useI18n } from './i18n'
import type { GraphEdge, GraphNode } from './features/graph/types'
import { nodeLabel } from './utils'

function nodeLocation(node: GraphNode, unknown: string): string {
  const file = node.file_path.trim()
  const line = node.start_line > 0 ? `${node.start_line}${node.end_line && node.end_line !== node.start_line ? `-${node.end_line}` : ''}` : unknown
  if (file) return `${file}:${line}`
  return node.package || unknown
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
