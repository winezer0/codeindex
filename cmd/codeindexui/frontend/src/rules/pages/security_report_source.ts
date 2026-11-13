import type { Candidate, Evidence } from '../features/audit/types'

const SOURCE_CODE = 'source_code'
const WINDOW_LINES = 15
const MERGED_LINES = 30
const EXCERPT_CHARACTERS = 4000
const ISSUE_EXCERPTS = 6
const ISSUE_LINES = 120
const ISSUE_CHARACTERS = 16000
type SourceExcerpt = {
  file: string; line_start: number; line_end: number; symbol?: string; code: string; truncated: boolean
}

// mergeExcerpt combines compatible overlapping source without hiding conflicting snapshots.
function mergeExcerpt(left: SourceExcerpt, right: SourceExcerpt): SourceExcerpt | undefined {
  if (left.file !== right.file || !left.line_start || !right.line_start || right.line_start < left.line_start ||
    right.line_start > left.line_end + 1 || Math.max(left.line_end, right.line_end) - left.line_start + 1 > MERGED_LINES) return
  const lines = left.code.split('\n')
  const incoming = right.code.split('\n')
  const offset = right.line_start - left.line_start
  if (incoming.some((line, index) => offset + index < lines.length && lines[offset + index] !== line)) return
  const code = [...lines, ...incoming.slice(Math.max(0, lines.length - offset))].join('\n')
  if (code.length > EXCERPT_CHARACTERS) return
  return { ...left, symbol: left.symbol === right.symbol ? left.symbol : undefined, code,
    line_end: Math.max(left.line_end, right.line_end), truncated: left.truncated || right.truncated }
}

// boundSourceExcerpts deduplicates and merges compatible code before applying a per-issue budget.
export function boundSourceExcerpts(excerpts: SourceExcerpt[], preferred?: { file_path: string; line_start: number }) {
  const distinct = [...new Map(excerpts.map((item) => [JSON.stringify([item.file, item.line_start, item.line_end, item.code]), item])).values()]
  const merged: SourceExcerpt[] = []
  for (const excerpt of distinct.sort((a, b) => a.file.localeCompare(b.file) || a.line_start - b.line_start)) {
    const previous = merged.at(-1)
    const combined = previous && mergeExcerpt(previous, excerpt)
    if (combined) merged[merged.length - 1] = combined
    else merged.push(excerpt)
  }
  const selected: SourceExcerpt[] = []
  // priority retains the issue location before less relevant context when the budget is exhausted.
  const priority = (item: SourceExcerpt) => preferred && item.file === preferred.file_path &&
    (item.line_start ? preferred.line_start >= item.line_start && preferred.line_start <= item.line_end : true) ? 0 : 1
  merged.sort((a, b) => priority(a) - priority(b))
  let lines = 0
  let characters = 0
  for (const excerpt of merged) {
    const count = excerpt.code.split('\n').length
    if (selected.length >= ISSUE_EXCERPTS || lines + count > ISSUE_LINES || characters + excerpt.code.length > ISSUE_CHARACTERS) continue
    selected.push(excerpt)
    lines += count
    characters += excerpt.code.length
  }
  return { excerpts: selected, omitted: merged.length - selected.length }
}

// evidenceWindows retains each known call site and uses symbol text only when coordinates are uncertain.
function evidenceWindows(evidence: Evidence, candidate: Candidate): SourceExcerpt[] {
  const location = evidence.location
  if (evidence.type !== SOURCE_CODE || !evidence.snippet || !location?.file_path) return []
  const start = location.line_start || 0
  const lines = evidence.snippet.split(/\r?\n/)
  const known = start > 0 && (!location.line_end || lines.length === location.line_end - start + 1)
  const graph = (candidate.evidence || []).filter((item) => item.graph_path)
  const nodes = graph.flatMap((item) => Object.values(item.graph_nodes || {}))
  const node = nodes.find((item) => item.file_path === location.file_path && item.start_line === start && start > 0)
  const edges = graph.flatMap((item) => item.graph_path?.edges || []).filter((edge) =>
    edge.source_file === location.file_path && (edge.line || 0) >= start && (!location.line_end || (edge.line || 0) <= location.line_end))
  const candidateLine = candidate.location.file_path === location.file_path ? candidate.location.line_start : 0
  const positions = known ? [...new Set([candidateLine, ...edges.map((edge) => edge.line || 0)])]
    .filter((line) => line >= start && line < start + lines.length).map((line) => line - start) : []
  if (!known) {
    const targets = graph.flatMap((item) => (item.graph_path?.edges || []).filter((edge) => edges.includes(edge))
      .map((edge) => item.graph_nodes?.[edge.to]?.name).filter((name): name is string => Boolean(name)))
    lines.forEach((line, index) => { if (targets.some((name) => line.includes(`${name}(`))) positions.push(index) })
  }
  if (!positions.length) positions.push(0)
  return positions.map((target) => {
    const offset = Math.max(0, target - 3)
    const code = lines.slice(offset, offset + WINDOW_LINES).join('\n')
    const excerpt = code.slice(0, EXCERPT_CHARACTERS)
    return { file: location.file_path!, line_start: known ? start + offset : 0,
      line_end: known ? start + offset + excerpt.split('\n').length - 1 : 0,
      symbol: location.symbol || node?.qual_name || node?.name, code: excerpt,
      truncated: offset > 0 || offset + WINDOW_LINES < lines.length || excerpt.length < code.length }
  })
}

// collectSourceExcerpts reads only already-loaded evidence without issuing source requests.
export function collectSourceExcerpts(candidate: Candidate) {
  const excerpts = (candidate.evidence || []).flatMap((item) => evidenceWindows(item, candidate))
  return boundSourceExcerpts(excerpts, candidate.location)
}
