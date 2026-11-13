import type { AuditReport, Candidate, Evidence } from '../features/audit/types'
import type { AuditGraphPathNode } from '../features/flow/types'
import { edgeEndpointLabel } from '../utils'
import { translate, type Locale } from '../i18n'
import { buildSecurityDiagnostics } from './security_diagnostic_model'
import { renderAuditMarkdown } from './security_report_markdown'
import { collectSourceExcerpts } from './security_report_source'

export const ReportExportModes = { Compact: 'compact', Full: 'full', Markdown: 'markdown' } as const
export type ReportExportMode = typeof ReportExportModes[keyof typeof ReportExportModes]
const COMPACT_SCHEMA = 'codeindex-audit-summary/v1'
const JSON_MIME = 'application/json;charset=utf-8'
const MARKDOWN_MIME = 'text/markdown;charset=utf-8'
export type ReportExportContext = { project_root?: string; exported_at?: string; include_test_files?: boolean }

// uniqueValues removes equivalent projected records without changing their order.
function uniqueValues<T>(values: T[]): T[] {
  return [...new Map(values.map((value) => [JSON.stringify(value), value])).values()]
}

// meaningful removes empty optional fields while retaining false and zero.
function meaningful<T extends object>(value: T): T {
  return Object.fromEntries(Object.entries(value).filter(([, entry]) => entry !== undefined && entry !== null && entry !== '' && (!Array.isArray(entry) || entry.length > 0))) as T
}

// briefNode keeps readable source identity instead of repeating long graph identifiers.
function briefNode(id: string, node?: AuditGraphPathNode) {
  const fallback = edgeEndpointLabel(id)
  return meaningful({ name: node?.qual_name || node?.name || (fallback.includes('::') ? undefined : fallback), kind: node?.kind,
    file: node?.file_path, line_start: node?.start_line, line_end: node?.end_line, language: node?.language })
}

// briefEvidence retains matched expressions and locations, excluding full source-context copies.
function briefEvidence(evidence: Evidence) {
  if (evidence.graph_path || evidence.type === 'source_code') return undefined
  return meaningful({ role: evidence.role, type: evidence.type, location: evidence.location,
    matched_text: evidence.matched_text, summary: evidence.summary,
    snippet: evidence.snippet !== evidence.matched_text ? evidence.snippet : undefined })
}

// buildCompactReport projects an immutable report into a bounded-purpose human-readable export.
export function buildCompactReport(report: AuditReport, locale: Locale) {
  const nodes: ReturnType<typeof briefNode>[] = []
  const references = new Map<string, number>()
  // reference shares identical node descriptions across all finding paths.
  const reference = (id: string, info?: AuditGraphPathNode) => {
    const node = briefNode(id, info)
    const key = JSON.stringify([id, node])
    let index = references.get(key)
    if (index === undefined) { index = nodes.length; nodes.push(node); references.set(key, index) }
    return index
  }
  // finding projects only audit-facing fields; native execution snapshots stay in full exports.
  const finding = (candidate: Candidate) => {
    const source = collectSourceExcerpts(candidate)
    const paths = uniqueValues((candidate.evidence || []).flatMap((evidence) => {
      const path = evidence.graph_path
      if (!path?.node_ids?.length) return []
      const ids = new Map(path.node_ids.map((id) => [id, reference(id, evidence.graph_nodes?.[id])]))
      return [meaningful({ nodes: path.node_ids.map((id) => ids.get(id)),
        edges: (path.edges || []).map((edge) => meaningful({
          from: ids.get(edge.from) ?? reference(edge.from, evidence.graph_nodes?.[edge.from]),
          to: ids.get(edge.to) ?? reference(edge.to, evidence.graph_nodes?.[edge.to]), kind: edge.kind,
          file: edge.source_file, line: edge.line, confidence: edge.confidence, confidence_source: edge.confidence_source,
          state: edge.resolution_state, origin: edge.origin,
        })), confidence: path.confidence, confidence_source: path.confidence_source, state: path.state,
        truncated: path.truncated, lower_bound: path.lower_bound })]
    }))
    return meaningful({ id: candidate.id, rule_id: candidate.rule_id, rule_name: candidate.rule_name,
      type: candidate.type, severity: candidate.severity || candidate.claimed_severity, cwe: candidate.cwe,
      status: candidate.status, rule_type: candidate.rule_type, query_shape: candidate.query_shape,
      source_proven: candidate.source_proven, evidence_status: candidate.evidence_status, location: candidate.location,
      confidence: candidate.confidence, repair: candidate.repair, paths,
      source_excerpts: source.excerpts, source_excerpts_omitted: source.omitted || undefined,
      evidence: uniqueValues((candidate.evidence || []).map(briefEvidence).filter((item) => item !== undefined)),
    })
  }
  const findings = (report.candidates?.candidates || []).map(finding)
  const diagnostics = buildSecurityDiagnostics(report.incomplete_analyses || []).map((rule) => meaningful({
    rule_id: rule.id, rule_name: rule.name || report.rules?.find((item) => item.id === rule.id)?.name,
    groups: rule.groups.map((group) => ({ reason: translate(locale, group.label), stage: translate(locale, group.stage),
      scope: translate(locale, group.scope), nature: group.kind, count: group.occurrences.length,
      locations: uniqueValues(group.occurrences.filter((entry) => entry.file && entry.line > 0).map((entry) => meaningful({ file: entry.file, line: entry.line, column: entry.column || undefined }))),
    })), statistics: rule.statistics.map((stat) => ({ stage: translate(locale, stat.stage), nodes: stat.nodes, edges: stat.edges })),
  }))
  const usedRules = new Set([...findings.map((item) => item.rule_id), ...diagnostics.map((item) => item.rule_id)].filter(Boolean))
  const severities: Record<string, number> = {}
  for (const item of findings) { const key = item.severity || 'unknown'; severities[key] = (severities[key] || 0) + 1 }
  return { schema: COMPACT_SCHEMA, language: locale, summary: report.summary, metadata: report.metadata,
    counts: { findings: findings.length, severities, incomplete_rules: diagnostics.length },
    rules: uniqueValues((report.rules || []).filter((rule) => usedRules.has(rule.id)).map((rule) => meaningful({
      id: rule.id, name: rule.name, description: rule.description, severity: rule.severity, category: rule.category,
    }))), findings, nodes, diagnostics }
}

export type CompactAuditReport = ReturnType<typeof buildCompactReport>

// serializeAuditReport keeps full evidence intact and uses an explicit compact projection by default.
export function serializeAuditReport(report: AuditReport, mode: ReportExportMode, locale: Locale, context: ReportExportContext = {}): string {
  if (mode === ReportExportModes.Markdown) return renderAuditMarkdown(buildCompactReport(report, locale), locale, context)
  return JSON.stringify(mode === ReportExportModes.Full ? report : buildCompactReport(report, locale), null, 2)
}

// downloadAuditReport releases the URL after the browser has started the download.
export function downloadAuditReport(content: string, mode: ReportExportMode): void {
  const markdown = mode === ReportExportModes.Markdown
  const url = URL.createObjectURL(new Blob([content], { type: markdown ? MARKDOWN_MIME : JSON_MIME }))
  const link = document.createElement('a')
  try {
    link.href = url
    link.download = `security-audit-${mode}.${markdown ? 'md' : 'json'}`
    document.body.append(link)
    link.click()
  } finally {
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
}
