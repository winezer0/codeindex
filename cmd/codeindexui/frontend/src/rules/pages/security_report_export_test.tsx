// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { AuditReport, Candidate, SecurityRule } from '../features/audit/types'
import { I18nProvider } from '../i18n'
import { ResolutionStates } from '../graph_contract'
import { SecurityExportDialog } from './security_export_dialog'
import { buildCompactReport, downloadAuditReport, ReportExportModes, serializeAuditReport } from './security_report_export'
import { boundSourceExcerpts, collectSourceExcerpts } from './security_report_source'

const path = { id: 'path', node_ids: ['NODE::source', 'NODE::sink'], confidence: 0.9, state: ResolutionStates.Candidate, truncated: true, edges: [{ from: 'NODE::source', to: 'NODE::sink', kind: 'calls', confidence: 0, resolution_state: ResolutionStates.Candidate }] }
const graphNodes = { 'NODE::source': { id: 'NODE::source', name: 'Input', file_path: 'main.go', start_line: 2 }, 'NODE::sink': { id: 'NODE::sink', name: 'Exec', file_path: 'main.go', start_line: 8 } }
const candidate: Candidate = { id: 'result', rule_id: 'r1', type: 'injection.command', status: 'sink_only', source_proven: false, severity: 'high', location: { file_path: 'main.go', line_start: 8, line_end: 8 }, evidence: [
  { role: 'flow', type: 'graph_path', graph_path: path, graph_nodes: graphNodes },
  { role: 'flow', type: 'graph_path', graph_path: path, graph_nodes: graphNodes },
  { role: 'match', type: 'rule_match', matched_text: 'exec(command)', snippet: 'exec(command)', location: { file_path: 'main.go', line_start: 8 } },
  { role: 'context', type: 'source_code', snippet: 'huge source copy'.repeat(500) },
] }
const report: AuditReport = { summary: 'Two findings', candidates: { candidates: [candidate, { ...candidate, id: 'result2' }] },
  rules: [{ id: 'r1', name: 'Exec rule', description: 'Command execution', severity: 'high', category: 'injection.command', test_cases: [{ name: 'large fixture', files: [{ content: 'fixture'.repeat(500) }] }] } as SecurityRule],
  incomplete_analyses: [{ engine: 'rule', rule_id: 'r1', code: 'rule_execution_incomplete', evidence: { node: { pair: { gaps: [{ id: 'first', code: 'callsite_conflict', scope: 'root', diagnostic: { code: 'callsite_conflict', file_path: 'main.go', line: 8 } }, { id: 'second', code: 'callsite_conflict', scope: 'root', diagnostic: { code: 'callsite_conflict', file_path: 'main.go', line: 8 } }] } } } }],
}

afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.unstubAllGlobals(); vi.useRealTimers() })

it('removes native duplicates and source fixtures while keeping findings and uncertain paths', () => {
  const original = JSON.stringify(report)
  const raw = { ...report, rule_scan_executions: [{ huge: 'raw'.repeat(1000) }], raw_finding: candidate }
  const compact = buildCompactReport(raw, 'en-US')
  expect(compact.counts).toEqual({ findings: 2, severities: { high: 2 }, incomplete_rules: 1 })
  expect(compact.findings).toHaveLength(2)
  expect(compact.findings[0].source_proven).toBe(false)
  expect(compact.findings[0].paths).toHaveLength(1)
  expect(compact.findings[0].paths[0]).toMatchObject({ nodes: [0, 1], confidence: 0.9, state: ResolutionStates.Candidate, truncated: true, edges: [{ from: 0, to: 1, confidence: 0 }] })
  expect(compact.nodes).toEqual([{ name: 'Input', file: 'main.go', line_start: 2 }, { name: 'Exec', file: 'main.go', line_start: 8 }])
  expect(compact.diagnostics[0].groups[0]).toMatchObject({ reason: 'Call-site binding conflict', count: 1, locations: [{ file: 'main.go', line: 8 }] })
  const serialized = JSON.stringify(compact)
  expect(serialized).not.toMatch(/NODE::|raw_finding|rule_scan_executions|test_cases|huge source copy/)
  expect(compact.findings[0].evidence).toEqual([{ role: 'match', type: 'rule_match', location: { file_path: 'main.go', line_start: 8 }, matched_text: 'exec(command)' }])
  expect(serialized.length).toBeLessThan(JSON.stringify(raw).length / 5)
  expect(JSON.stringify(report)).toBe(original)
})

it('preserves full reports including unknown backend fields', () => {
  const raw = { ...report, unknown_native_field: { arbitrary: true } }
  expect(JSON.parse(serializeAuditReport(raw, ReportExportModes.Full, 'zh-CN'))).toEqual(raw)
})

it('exports zero-finding and diagnostic-only scans without claiming completeness', () => {
  const empty = buildCompactReport({ summary: 'Zero findings' }, 'en-US')
  expect(empty.findings).toEqual([])
  expect(empty.nodes).toEqual([])
  const incomplete = buildCompactReport({ summary: 'Incomplete', incomplete_analyses: report.incomplete_analyses }, 'zh-CN')
  expect(incomplete.counts.findings).toBe(0)
  expect(incomplete.diagnostics[0].groups[0].reason).toBe('调用点绑定冲突')
})

it('keeps missing node details and off-path edge endpoints referentially valid', () => {
  const scan: AuditReport = { summary: '', candidates: { candidates: [{ ...candidate, evidence: [{ role: 'flow', type: 'graph_path', graph_path: { node_ids: ['unresolved'], edges: [{ from: 'unresolved', to: 'extra', kind: 'calls' }] } }] }] } }
  const compact = buildCompactReport(scan, 'en-US')
  expect(compact.findings[0].paths[0].edges[0]).toMatchObject({ from: 0, to: 1 })
  expect(compact.nodes).toHaveLength(2)
})

it('opens with compact selected, shows scope and size, supports full download', () => {
  const createURL = vi.fn().mockReturnValue('blob:test')
  vi.stubGlobal('URL', { createObjectURL: createURL, revokeObjectURL: vi.fn() })
  const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
  render(<I18nProvider locale="en-US"><SecurityExportDialog report={report} /></I18nProvider>)
  const trigger = screen.getByRole('button', { name: 'Export Results' })
  fireEvent.click(trigger)
  expect(screen.getByRole('radio', { name: /Audit report \(JSON\)/ }).getAttribute('checked')).not.toBeNull()
  expect(screen.getByText(/regardless of current filters or pagination/)).toBeTruthy()
  expect(screen.getByText(/Estimated file size:/)).toBeTruthy()
  fireEvent.click(screen.getByRole('radio', { name: /Full evidence/ }))
  fireEvent.click(screen.getByRole('button', { name: 'Download JSON' }))
  expect(click).toHaveBeenCalledTimes(1)
  expect(createURL).toHaveBeenCalledTimes(1)
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(document.activeElement).toBe(trigger)
  fireEvent.click(trigger)
  expect((screen.getByRole('radio', { name: /Audit report \(JSON\)/ }) as HTMLInputElement).checked).toBe(true)
})

it('keeps failures visible and closes with Escape without downloading', () => {
  vi.stubGlobal('URL', { createObjectURL: vi.fn(() => { throw new Error('denied') }) })
  render(<I18nProvider locale="zh-CN"><SecurityExportDialog report={report} /></I18nProvider>)
  fireEvent.click(screen.getByRole('button', { name: '导出结果' }))
  fireEvent.click(screen.getByRole('button', { name: '下载 JSON' }))
  expect(screen.getByText('报告导出失败，请重试。')).toBeTruthy()
  fireEvent.keyDown(document, { key: 'Escape' })
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('downloads using an attached link and defers URL cleanup even on click failure', () => {
  vi.useFakeTimers()
  const revoke = vi.fn()
  vi.stubGlobal('URL', { createObjectURL: vi.fn().mockReturnValue('blob:test'), revokeObjectURL: revoke })
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    expect(this.isConnected).toBe(true)
    expect(this.download).toBe('security-audit-compact.json')
    throw new Error('click failed')
  })
  expect(() => downloadAuditReport('{}', ReportExportModes.Compact)).toThrow('click failed')
  expect(document.querySelector('a')).toBeNull()
  expect(revoke).not.toHaveBeenCalled()
  vi.runAllTimers()
  expect(revoke).toHaveBeenCalledWith('blob:test')
})

it('disables unavailable reports and clears dialogs on report replacement', () => {
  const { rerender } = render(<I18nProvider locale="en-US"><SecurityExportDialog /></I18nProvider>)
  expect((screen.getByRole('button', { name: 'Export Results' }) as HTMLButtonElement).disabled).toBe(true)
  rerender(<I18nProvider locale="en-US"><SecurityExportDialog report={report} /></I18nProvider>)
  fireEvent.click(screen.getByRole('button', { name: 'Export Results' }))
  rerender(<I18nProvider locale="en-US"><SecurityExportDialog report={{ summary: 'New scan' }} /></I18nProvider>)
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('renders Markdown with readable paths, confidence, uncertainty and deduplicated diagnostics', () => {
  const markdown = serializeAuditReport(report, ReportExportModes.Markdown, 'zh-CN')
  expect(markdown).toContain('# 代码安全审计报告\n\n## 1. 审计概览')
  expect(markdown).toContain('## 2. 风险摘要')
  expect(markdown).toContain('### R-001 命令执行风险待核查 · main.go:8')
  expect(markdown).toContain('2 条规则命中，归并为 1 个待核查风险点；已证实问题 0 个')
  expect(markdown).toContain('路径解析可信度: 90%')
  expect(markdown).toContain('| 1 | Input | main.go:2 | — | — |')
  expect(markdown).not.toContain('| 起点 | 目标 |')
  expect(markdown).toContain('搜索达到预算限制，可能仍有路径尚未发现。')
  expect(markdown).toContain('```\nexec(command)\n```')
  expect(markdown).toContain('| 调用点绑定冲突 | 节点查询 · 端点配对 | 查询起点 | 1 |')
  expect(markdown).not.toMatch(/NODE::|raw_finding|rule_scan_executions|test_cases|huge source copy/)
})

it('escapes Markdown layout and HTML while safely fencing source fragments', () => {
  const hostile: AuditReport = { summary: '<script>alert(1)</script>\n# injected', candidates: { candidates: [{ ...candidate, rule_name: 'rule|[*](bad)<script>alert(1)</script>\n# injected', repair: '<img src=x>', evidence: [{ role: 'match', type: 'rule_match', matched_text: '```\n# source\n```' }] }] } }
  const markdown = serializeAuditReport(hostile, ReportExportModes.Markdown, 'en-US')
  expect(markdown).toContain('&lt;script&gt;alert(1)&lt;/script&gt; \\# injected')
  expect(markdown).toContain('rule\\|\\[\\*\\](bad)')
  expect(markdown).toContain('````\n```\n# source\n```\n````')
  expect(markdown).toContain('&lt;img src=x&gt;')
  expect(markdown).toContain('The active rules did not return propagation evidence.')
  expect(markdown).not.toContain('<script>')
})

it('exports an empty English Markdown report with explicit zero-finding wording', () => {
  const markdown = serializeAuditReport({ summary: 'No findings' }, ReportExportModes.Markdown, 'en-US')
  expect(markdown).toContain('# Code security audit report')
  expect(markdown).toContain('grouped into 0 review items; 0 issues are confirmed.')
  expect(markdown).toContain('The scan returned no findings. Check diagnostics to assess analysis completeness.')
  expect(markdown).toContain('No analysis diagnostics were recorded in this report.')
  expect(markdown.endsWith('\n')).toBe(true)
})

it('selects Markdown and downloads the matching extension and MIME type', () => {
  vi.useFakeTimers()
  const create = vi.fn().mockReturnValue('blob:markdown')
  vi.stubGlobal('URL', { createObjectURL: create, revokeObjectURL: vi.fn() })
  const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    expect(this.download).toBe('security-audit-markdown.md')
  })
  render(<I18nProvider locale="zh-CN"><SecurityExportDialog report={report} /></I18nProvider>)
  fireEvent.click(screen.getByRole('button', { name: '导出结果' }))
  expect(screen.getAllByRole('radio')).toHaveLength(3)
  fireEvent.click(screen.getByRole('radio', { name: /审计报告（Markdown）/ }))
  fireEvent.click(screen.getByRole('button', { name: '下载 Markdown' }))
  expect(click).toHaveBeenCalledTimes(1)
  expect((create.mock.calls[0][0] as Blob).type).toBe('text/markdown;charset=utf-8')
  vi.runAllTimers()
})

it('records project metadata without inventing scan timestamps or verification', () => {
  const sourceProven = { ...report, candidates: { candidates: [{ ...candidate, status: 'supported', source_proven: true }] } }
  const markdown = serializeAuditReport(sourceProven, ReportExportModes.Markdown, 'en-US', { project_root: 'C:\\repo\\demo', exported_at: '2026-11-17T12:00:00Z', include_test_files: false })
  expect(markdown).toContain('| Project | demo |')
  expect(markdown).toContain('| Report export time | 2026-11-17T12:00:00Z |')
  expect(markdown).not.toContain('| Scan completion time |')
  expect(markdown).not.toContain('| Test files included |')
  expect(markdown).toContain('0 issues are confirmed.')
  expect(markdown).toContain('| Input-source evidence flag (source\\_proven) | true |')
})

it.each([true, false])('exports scan-owned metadata instead of current page settings: %s', (included) => {
  const metadata = { completed_at: '2026-11-18T01:00:00+08:00', include_test_files: included }
  const scan = { ...report, metadata }
  const markdown = serializeAuditReport(scan, ReportExportModes.Markdown, 'en-US', { include_test_files: !included })
  expect(markdown).toContain('| Scan completion time | 2026-11-18T01:00:00+08:00 |')
  expect(markdown).toContain(`| Test files included | ${included ? 'Yes' : 'No'} |`)
  expect(buildCompactReport(scan, 'en-US').metadata).toEqual(metadata)
  expect(JSON.parse(serializeAuditReport(scan, ReportExportModes.Full, 'en-US')).metadata).toEqual(metadata)
})

it('keeps different locations separate and extracts bounded local source evidence', () => {
  const code = Array.from({ length: 60 }, (_, index) => `line ${index + 1}`).join('\n')
  const first = { ...candidate, location: { file_path: 'main.go', line_start: 20, line_end: 20 }, evidence: [{ role: 'context', type: 'source_code', snippet: code, location: { file_path: 'main.go', line_start: 1 } }] }
  const input: AuditReport = { summary: '', candidates: { candidates: [first, { ...first, id: 'different', location: { ...first.location, line_start: 25 } }] } }
  const compact = buildCompactReport(input, 'en-US')
  expect(compact.findings[0].source_excerpts[0]).toMatchObject({ line_start: 17, line_end: 31, truncated: true })
  const markdown = serializeAuditReport(input, ReportExportModes.Markdown, 'en-US')
  expect(markdown).toContain('grouped into 2 review items')
  expect(markdown).toContain('main.go:17-31')
  expect(markdown).toContain('line 20')
  expect(markdown).not.toContain('line 60')
})

it('does not merge findings with unknown positions or treat graph certainty as vulnerability certainty', () => {
  const unknown = { ...candidate, location: { file_path: '', line_start: 0, line_end: 0 }, source_proven: true, status: 'supported' }
  const scan: AuditReport = { summary: '', candidates: { candidates: [unknown, { ...unknown, id: 'other' }] } }
  const markdown = serializeAuditReport(scan, ReportExportModes.Markdown, 'zh-CN')
  expect(markdown).toContain('归并为 2 个待核查风险点；已证实问题 0 个')
  expect(markdown).toContain('不代表漏洞成立概率')
  expect(markdown).not.toContain('不能据此认定存在命令注入')
  expect(markdown).not.toContain('潜在影响与触发条件')
  const appendix = markdown.indexOf('## 5. 技术附录')
  expect(markdown.slice(0, appendix)).not.toContain('rule-result')
  expect(markdown.slice(0, appendix)).not.toContain('r1 |')
})

it('does not assign function coordinates to snippets with extra context lines', () => {
  const evidence = { role: 'context', type: 'source_code', snippet: 'before\nfunc start() {\n db.Exec(query)\n}\nafter', location: { file_path: 'main.go', line_start: 7, line_end: 9 } }
  const input: AuditReport = { summary: '', candidates: { candidates: [{ ...candidate, evidence: [...candidate.evidence!, evidence] }] } }
  const compact = buildCompactReport(input, 'zh-CN')
  expect(compact.findings[0].source_excerpts[0]).toMatchObject({ line_start: 0, line_end: 0 })
  const md = serializeAuditReport(input, ReportExportModes.Markdown, 'zh-CN')
  expect(md).not.toContain('该片段包含额外上下文')
  expect(md).not.toContain('main.go:7-11')
})

it('includes existing upstream source across files once without fetching source', () => {
  const fetch = vi.fn()
  vi.stubGlobal('fetch', fetch)
  const source = { role: 'context', type: 'source_code', snippet: 'func handler() {\n run(input)\n}',
    location: { file_path: 'handler.go', line_start: 10, line_end: 12, symbol: 'app.handler' } }
  const scan: AuditReport = { summary: '', candidates: { candidates: [{ ...candidate,
    evidence: [...candidate.evidence!, source, { ...source }] }] } }
  const markdown = serializeAuditReport(scan, ReportExportModes.Markdown, 'zh-CN')
  expect(markdown).toContain('handler.go:10-12 · app.handler')
  expect(markdown.split('func handler() {')).toHaveLength(2)
  expect(markdown).toContain(' run(input)')
  expect(fetch).not.toHaveBeenCalled()
})

it('preserves existing source with unknown coordinates without inventing line numbers', () => {
  const scan: AuditReport = { summary: '', candidates: { candidates: [{ ...candidate, evidence: [
    { role: 'context', type: 'source_code', snippet: 'func entry() { run() }', location: { file_path: 'entry.go' } },
  ] }] } }
  const markdown = serializeAuditReport(scan, ReportExportModes.Markdown, 'en-US')
  expect(markdown).toContain('func entry() { run() }')
  expect(markdown).not.toContain('entry.go:1')
})

it('retains multiple call sites in one function, merges overlapping windows and references code from paths', () => {
  const edges = [10, 12, 45].map((line) => ({ from: 'caller', to: 'sink', kind: 'calls', source_file: 'upstream.go', line }))
  const code = Array.from({ length: 60 }, (_, index) => `line ${index + 1}`).join('\n')
  const scan: AuditReport = { summary: '', candidates: { candidates: [{ ...candidate, evidence: [
    { role: 'flow', type: 'graph_path', graph_path: { node_ids: ['caller', 'sink'], edges }, graph_nodes: {
      caller: { id: 'caller', name: 'Caller', file_path: 'upstream.go', start_line: 1, end_line: 60 }, sink: { id: 'sink', name: 'Exec' },
    } },
    { role: 'context', type: 'source_code', snippet: code, location: { file_path: 'upstream.go', line_start: 1, line_end: 60 } },
  ] }] } }
  const excerpts = buildCompactReport(scan, 'en-US').findings[0].source_excerpts
  expect(excerpts.map((item) => [item.line_start, item.line_end])).toEqual([[7, 23], [42, 56]])
  expect(excerpts[1].code).toContain('line 45')
  const markdown = serializeAuditReport(scan, ReportExportModes.Markdown, 'en-US')
  expect(markdown).toContain('##### C-001 upstream.go:7-23 · Caller')
  expect(markdown).toContain('| 2 | Exec | Symbol source location not supplied | Calls | upstream.go:10 | C-001 |')
  expect(markdown).toContain('Source reference')
})

it('keeps incompatible source snapshots and unknown-coordinate excerpts separate', () => {
  const base = { file: 'a.go', line_start: 1, line_end: 2, code: 'a\nb', truncated: false }
  const result = boundSourceExcerpts([base, { ...base }, { ...base, code: 'x\ny' },
    { ...base, line_start: 0, line_end: 0 }, { ...base, line_start: 0, line_end: 0, code: 'unknown' }])
  expect(result.excerpts.map((item) => item.code)).toEqual(['a\nb', 'unknown', 'a\nb', 'x\ny'])
  expect(result.omitted).toBe(0)
})

it('bounds grouped source and gives the sensitive operation budget priority', () => {
  const excerpts = Array.from({ length: 8 }, (_, index) => ({ file: `${index}.go`, line_start: 1, line_end: 1, code: `code ${index}`, truncated: false }))
  const result = boundSourceExcerpts(excerpts, { file_path: '7.go', line_start: 1 })
  expect(result.excerpts.map((item) => item.file)).toEqual(['7.go', '0.go', '1.go', '2.go', '3.go', '4.go'])
  expect(result.omitted).toBe(2)
  const scan: AuditReport = { summary: '', candidates: { candidates: [{ ...candidate, evidence: excerpts.map((item) => ({
    type: 'source_code', role: 'context', snippet: item.code, location: { file_path: item.file, line_start: 1, line_end: 1 },
  })) }] } }
  expect(serializeAuditReport(scan, ReportExportModes.Markdown, 'zh-CN')).toContain('部分上下文已省略')
})

it('enforces line and character budgets as well as the excerpt count', () => {
  const excerpts = Array.from({ length: 6 }, (_, index) => ({ file: `${index}.go`, line_start: 1, line_end: 30,
    code: Array.from({ length: 30 }, () => 'x').join('\n'), truncated: false }))
  expect(boundSourceExcerpts(excerpts).excerpts).toHaveLength(4)
  const large = excerpts.map((item) => ({ ...item, code: 'x'.repeat(4000) }))
  expect(boundSourceExcerpts(large).excerpts).toHaveLength(4)
})

it('bounds long lines and locates every named call when snippet coordinates are unreliable', () => {
  const evidence = [
    { role: 'flow', type: 'graph_path', graph_path: { node_ids: ['a', 'b'], edges: [{ from: 'a', to: 'b', kind: 'calls', source_file: 'caller.go', line: 20 }] }, graph_nodes: { b: { id: 'b', name: 'Exec' } } },
    { role: 'context', type: 'source_code', location: { file_path: 'caller.go', line_start: 1, line_end: 59 },
      snippet: Array.from({ length: 60 }, (_, index) => index === 20 || index === 50 ? 'Exec(query)' : `line ${index}`).join('\n') },
  ]
  const source = collectSourceExcerpts({ ...candidate, evidence })
  expect(source.excerpts).toHaveLength(2)
  expect(source.excerpts.every((item) => item.line_start === 0 && item.code.includes('Exec(query)'))).toBe(true)
  const long = collectSourceExcerpts({ ...candidate, evidence: [{ role: 'context', type: 'source_code', snippet: 'x'.repeat(5000), location: { file_path: 'long.go', line_start: 1 } }] })
  expect(long.excerpts[0].code).toHaveLength(4000)
  expect(long.excerpts[0].truncated).toBe(true)
})
