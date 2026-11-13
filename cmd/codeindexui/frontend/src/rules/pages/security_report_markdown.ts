import { labelSeverity, translate, type Locale, type MessageKey } from '../i18n'
import { labelEdge } from '../i18n'
import type { CompactAuditReport, ReportExportContext } from './security_report_export'
import { boundSourceExcerpts } from './security_report_source'

type Finding = CompactAuditReport['findings'][number]
type Path = Finding['paths'][number]
type Location = { file_path?: string; line_start?: number; line_end?: number; symbol?: string }
const riskTitles: Record<string, MessageKey> = {
  'injection.sql': 'auditRiskSQL', 'injection.command': 'auditRiskCommand',
}

// inline escapes Markdown and HTML so source-controlled text cannot alter the report layout.
function inline(value: unknown): string {
  return String(value ?? '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/([\\`*_{}[\]#|!])/g, '\\$1').replace(/[\r\n]+/g, ' ')
}

// table builds rows with escaped cells, including multiline source paths and descriptions.
function table(headers: string[], rows: unknown[][]): string {
  return [headers, headers.map(() => '---'), ...rows].map((row) => `| ${row.map(inline).join(' | ')} |`).join('\n')
}

// fenced chooses a delimiter longer than any source backtick sequence.
function fenced(value: string): string {
  const delimiter = '`'.repeat(Math.max(3, ...(value.match(/`+/g) || []).map((run) => run.length + 1)))
  return `${delimiter}\n${value}\n${delimiter}`
}

// locationLabel formats source coordinates without inventing missing positions.
function locationLabel(location: Location | undefined, locale: Locale): string {
  if (!location?.file_path) return translate(locale, 'unknownLocation')
  const line = location.line_start && location.line_start > 0 ? `:${location.line_start}${location.line_end && location.line_end > location.line_start ? `-${location.line_end}` : ''}` : ''
  return `${location.file_path}${line}${location.symbol ? ` · ${location.symbol}` : ''}`
}

// confidenceLabel preserves unknown confidence and renders zero as a valid percentage.
function confidenceLabel(value: number | undefined, locale: Locale): string {
  return value === undefined || !Number.isFinite(value) ? translate(locale, 'unknown') : `${Math.round(value * 100)}%`
}

// unique retains distinct evidence and paths while merging repeated observations at one risk location.
function unique<T>(values: T[]): T[] {
  return [...new Map(values.map((value) => [JSON.stringify(value), value])).values()]
}

// groupIssues merges only findings with the same rule, location and evidence status.
function groupIssues(findings: Finding[]): Finding[][] {
  const groups = new Map<string, Finding[]>()
  for (const finding of findings) {
    const key = JSON.stringify([finding.rule_id || finding.rule_name || finding.id, finding.type, finding.severity,
      finding.status, finding.query_shape, finding.source_proven, finding.evidence_status, finding.location,
      finding.location.file_path && finding.location.line_start > 0 ? '' : finding.id])
    const group = groups.get(key) || []
    group.push(finding)
    groups.set(key, group)
  }
  return [...groups.values()]
}

// issueTitle describes a reviewable risk rather than presenting a function name as a vulnerability.
function issueTitle(finding: Finding, locale: Locale): string {
  const key = riskTitles[finding.type] || 'auditRiskGeneric'
  return `${translate(locale, key)} · ${locationLabel(finding.location, locale)}`
}

// renderPath keeps one readable chain and distinguishes symbol declarations from local call sites.
function renderPath(path: Path, report: CompactAuditReport, index: number, locale: Locale, snippets: Finding['source_excerpts']): string {
  const t = (key: MessageKey) => translate(locale, key)
  const rows = path.nodes.map((reference, step) => {
    const info = reference === undefined ? undefined : report.nodes[reference]
    const previous = path.nodes[step - 1]
    const edge = step > 0 ? path.edges?.find((item) => item.from === previous && item.to === reference) : undefined
    const sources = snippets.flatMap((snippet, snippetIndex) => {
      const callsite = edge?.file === snippet.file && edge.line && snippet.line_start > 0 && edge.line >= snippet.line_start && edge.line <= snippet.line_end
      const declaration = info?.file === snippet.file && (snippet.symbol === info.name ||
        (snippet.line_start > 0 && (info.line_start || 0) <= snippet.line_end && (info.line_end || info.line_start || 0) >= snippet.line_start))
      return callsite || declaration ? [`C-${String(snippetIndex + 1).padStart(3, '0')}`] : []
    })
    return [step + 1, info?.name || t('unknown'),
      info?.file ? locationLabel({ file_path: info.file, line_start: info.line_start, line_end: info.line_end }, locale) : t('auditSymbolUnavailable'),
      edge ? labelEdge(locale, edge.kind) : '—', edge?.file ? locationLabel({ file_path: edge.file, line_start: edge.line }, locale) : '—',
      ...(snippets.length ? [sources.join(', ') || t('auditSourceNotAvailable')] : [])]
  })
  const parts = [`##### ${translate(locale, 'pathNumber', { number: index + 1 })}`,
    table([t('reportMarkdownStep'), t('reportMarkdownFunction'), t('auditDefinition'), t('reportMarkdownRelation'), t('auditCallsite'),
      ...(snippets.length ? [t('auditSourceReference')] : [])], rows),
    `${t('auditPathConfidence')}: ${confidenceLabel(path.confidence, locale)}. ${t('auditConfidenceMeaning')}`]
  if (path.truncated) parts.push(`> ${t('scanDiagnosticTruncatedHint')}`)
  return parts.join('\n\n')
}

// renderIssue separates observed code facts from unproven exploit conditions.
function renderIssue(group: Finding[], report: CompactAuditReport, index: number, locale: Locale): string {
  const t = (key: MessageKey) => translate(locale, key)
  const finding = group[0]
  const paths = unique(group.flatMap((item) => item.paths || []))
  const evidence = unique(group.flatMap((item) => item.evidence || []))
  const source = boundSourceExcerpts(group.flatMap((item) => item.source_excerpts || []), finding.location)
  const snippets = source.excerpts
  const parts = [`### R-${String(index + 1).padStart(3, '0')} ${inline(issueTitle(finding, locale))}`,
    `**${t('severity')}**: ${inline(labelSeverity(locale, finding.severity || 'unknown'))} · **${t('auditConclusion')}**: ${t('auditPending')}`,
    `**${t('location')}**: ${inline(locationLabel(finding.location, locale))}`,
    `#### ${t('auditDescription')}`, translate(locale, 'auditObserved', { location: inline(locationLabel(finding.location, locale)), rule: inline(finding.rule_name || report.rules.find((rule) => rule.id === finding.rule_id)?.name || t('auditRuleMatch')) }),
    `#### ${t('auditCodeEvidence')}`,
  ]
  if (!snippets.length && !evidence.some((item) => item.snippet || item.matched_text)) parts.push(t('auditCodeUnavailable'))
  if (snippets.length) parts.push(t('auditSourceReferenceHint'))
  if (source.omitted || group.some((item) => item.source_excerpts_omitted)) parts.push(`> ${t('auditSourceBudgetHint')}`)
  for (const [snippetIndex, snippet] of snippets.entries()) {
    parts.push(`##### C-${String(snippetIndex + 1).padStart(3, '0')} ${inline(locationLabel({ file_path: snippet.file, line_start: snippet.line_start, line_end: snippet.line_end, symbol: snippet.symbol }, locale))}`, fenced(snippet.code))
  }
  for (const item of evidence) {
    if (!item.snippet && !item.matched_text) continue
    parts.push(inline(locationLabel(item.location, locale)), fenced(item.snippet || item.matched_text || ''))
  }
  parts.push(`#### ${t('auditPropagation')}`, table([t('reportMarkdownField'), t('reportMarkdownValue')], [
    [t('auditSourceFlag'), finding.source_proven === undefined ? t('auditNotRecorded') : String(finding.source_proven)],
    [t('ruleType'), finding.rule_type || t('auditNotRecorded')],
    [t('queryShape'), finding.query_shape || t('auditNotRecorded')],
  ]))
  if (paths.length) parts.push(...paths.map((path, pathIndex) => renderPath(path, report, pathIndex, locale, snippets)))
  else parts.push(t('noDataPathsHint'))
  const repairs = unique(group.map((item) => item.repair).filter((item): item is string => Boolean(item)))
  if (repairs.length) parts.push(`#### ${t('auditRecordedRepair')}`, ...repairs.map(inline))
  return parts.join('\n\n')
}

// renderAuditMarkdown presents rule observations as review items without inventing vulnerability verification.
export function renderAuditMarkdown(report: CompactAuditReport, locale: Locale, context: ReportExportContext = {}): string {
  const t = (key: MessageKey) => translate(locale, key)
  const groups = groupIssues(report.findings)
  const root = context.project_root?.replace(/\\/g, '/').replace(/\/$/, '')
  const parts = [`# ${t('reportMarkdownTitle')}`, `## 1. ${t('reportMarkdownOverview')}`,
    table([t('reportMarkdownField'), t('reportMarkdownValue')], [
      [t('auditProject'), root?.split('/').pop() || t('auditNotRecorded')], [t('auditScope'), root || t('auditNotRecorded')],
      [t('auditMethod'), t('auditMethodRule')], [t('auditRuleCount'), report.rules.length],
      [t('auditExportedAt'), context.exported_at || t('auditNotRecorded')],
      ...(report.metadata?.completed_at ? [[t('auditScanTime'), report.metadata.completed_at]] : []),
      ...(report.metadata?.include_test_files === undefined ? [] : [[t('auditTests'), t(report.metadata.include_test_files ? 'yes' : 'no')]]),
    ]), t('auditScopeLimit'),
    `## 2. ${t('auditRiskSummary')}`,
    translate(locale, 'auditSummary', { confirmed: 0, pending: groups.length, observations: report.findings.length }),
    table([t('severity'), t('auditConfirmed'), t('auditPending')], Object.entries(report.counts.severities).map(([severity]) => [
      labelSeverity(locale, severity), 0, groups.filter((group) => (group[0].severity || 'unknown') === severity).length,
    ])), t('auditSeverityMeaning'),
    `### ${t('auditConfirmed')}`, t('auditNoVerification'),
    `### ${t('auditPending')}`,
  ]
  if (!groups.length) parts.push(t('reportMarkdownEmpty'))
  else parts.push(table([t('reportMarkdownNumber'), t('auditRiskItem'), t('severity'), t('location')], groups.map((group, index) => [
    `R-${String(index + 1).padStart(3, '0')}`, issueTitle(group[0], locale), labelSeverity(locale, group[0].severity || 'unknown'), locationLabel(group[0].location, locale),
  ])))
  parts.push(`## 3. ${t('auditRiskDetails')}`)
  if (!groups.length) parts.push(t('reportMarkdownEmpty'))
  groups.forEach((group, index) => parts.push(renderIssue(group, report, index, locale)))
  parts.push(`## 4. ${t('auditLimits')}`, t('auditNoVerification'), t('auditScopeLimit'), t('auditConfidenceMeaning'),
    report.diagnostics.length ? t('scanDiagnosticImpact') : t('auditNoDiagnosticGuarantee'),
    `## 5. ${t('auditAppendix')}`, `### ${t('auditRuleReferences')}`)
  parts.push(table([t('reportMarkdownNumber'), t('reportMarkdownRuleID'), t('ruleName'), t('auditObservationIDs')], groups.map((group, index) => [
    `R-${String(index + 1).padStart(3, '0')}`, group[0].rule_id || t('unknown'), group[0].rule_name || report.rules.find((rule) => rule.id === group[0].rule_id)?.name || t('unknown'), group.map((item) => item.id).join(', '),
  ])))
  parts.push(`### ${t('reportMarkdownDiagnostics')}`, t('reportMarkdownDiagnosticHint'))
  if (!report.diagnostics.length) parts.push(t('reportMarkdownNoDiagnostics'))
  for (const rule of report.diagnostics) {
    parts.push(`#### ${inline(rule.rule_name || rule.rule_id || t('scanDiagnosticOtherStage'))}`,
      table([t('reportMarkdownReason'), t('reportMarkdownStage'), t('reportMarkdownScope'), t('reportMarkdownCount')], rule.groups.map((group) => [group.reason, group.stage, group.scope, group.count])))
  }
  return `${parts.filter(Boolean).join('\n\n')}\n`
}
