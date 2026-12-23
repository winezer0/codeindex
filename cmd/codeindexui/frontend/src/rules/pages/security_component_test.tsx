// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { loadSecurityRules, runSecurityScan } from '../api'
import type { AuditReport } from '../features/audit/types'
import type { Status } from '../features/workspace/types'
import { SecurityPage } from './security_page'

vi.mock('../api', () => ({ loadGraphFilterCatalog: vi.fn().mockResolvedValue({ node_kinds: [], edge_kinds: ['calls', 'value_flow'], callable_node_kinds: [] }), loadSecurityRules: vi.fn().mockResolvedValue({ rules: [] }), runSecurityScan: vi.fn() }))

const report: AuditReport = {
  summary: 'Two findings',
  candidates: { candidates: [
    {
      id: 'f1', rule_id: 'id-command-exec', class_id: 'command-exec', rule_type: 'call', status: 'candidate', type: 'Command Injection', severity: 'critical', cwe: 'CWE-78',
      location: { file_path: 'cmd.go', line_start: 12, line_end: 12, symbol: 'run' },
      data_flow: 'request -> exec', repair: 'Use an allowlist.',
      evidence: [
        { role: 'source', type: 'input', snippet: 'HTTP input', location: { file_path: 'cmd.go', line_start: 8 } },
        { role: 'sink', type: 'call', snippet: 'Command execution', location: { file_path: 'cmd.go', line_start: 12 } },
      ],
    },
    { id: 'f2', status: 'candidate', type: 'Weak Hash', severity: 'medium', location: { file_path: 'hash.go', line_start: 5, line_end: 5 } },
  ] },
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('SecurityPage', () => {
  it('keeps incomplete zero-finding reports visible and exportable', () => {
    const incomplete: AuditReport = {
      summary: 'Zero findings with incomplete analysis', candidates: { candidates: [] },
      incomplete_analyses: [{ engine: 'rule', rule_id: 'bounded', code: 'graph_query_incomplete', evidence: { evidence: { gaps: [{ id: 'gap', code: 'value_binding_budget' }] }, pairs: [{ source_id: 'source', target_id: 'sink', state: 'incomplete' }] } }],
    }
    const { container } = render(<SecurityPage status={{ ready: true, report: incomplete }} onReport={vi.fn()} />)
    expect(screen.queryByText('Some queries are incomplete. Zero findings do not establish that the scanned code is safe.')).toBeNull()
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(container.querySelector<HTMLButtonElement>('.security-export-button')?.disabled).toBe(false)
    fireEvent.change(screen.getByPlaceholderText('Filter results'), { target: { value: 'not-a-candidate' } })
    fireEvent.click(screen.getByRole('button', { name: 'Scan diagnostics (2)' }))
    expect(screen.getByRole('dialog', { name: 'Scan diagnostics (2)' }).getAttribute('aria-modal')).toBe('true')
    expect(screen.getByRole('heading', { name: 'bounded' })).toBeTruthy()
    expect(screen.getByText('Value binding budget exhausted ×1')).toBeTruthy()
    expect(screen.getByText('Incomplete ×1')).toBeTruthy()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Scan diagnostics (2)' }))
  })

  it('shows a localized partial-scan notice while results remain usable', async () => {
    vi.mocked(runSecurityScan).mockResolvedValue({ report, partial_error: 'native evidence is incomplete' })
    const onReport = vi.fn()
    const { rerender } = render(<SecurityPage status={{ ready: true }} onReport={onReport} />)
    fireEvent.click(screen.getByRole('button', { name: 'Run Scan' }))
    await waitFor(() => expect(onReport).toHaveBeenCalledWith(report))
    rerender(<SecurityPage status={{ ready: true, report }} onReport={onReport} />)
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(screen.queryByText('native evidence is incomplete')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Scan diagnostics (1)' }))
    expect(screen.getByText('Rule execution incomplete')).toBeTruthy()
    expect(screen.queryByText('native evidence is incomplete')).toBeNull()
    fireEvent.click(screen.getByLabelText('Close'))
    expect(screen.queryByRole('dialog')).toBeNull()
    rerender(<SecurityPage status={{ ready: true, report: { summary: 'Complete' } }} onReport={onReport} />)
    expect((screen.getByRole('button', { name: 'Scan diagnostics (0)' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('keeps candidates without graph or text evidence visible', () => {
    const { container } = render(<SecurityPage status={{ ready: true, report }} onReport={vi.fn()} />)
    expect(container.querySelector('.security-results-panel')).toBeTruthy()
    expect(screen.getByText('Two findings')).toBeTruthy()
    expect(container.querySelectorAll('.security-result-row')).toHaveLength(2)
    expect(screen.getByText('command-exec')).toBeTruthy()
    expect(screen.getByText('hash.go:5')).toBeTruthy()
    expect(screen.getAllByText('No data paths reported')).toHaveLength(2)
    const row = container.querySelector<HTMLElement>('.security-result-row')!
    fireEvent.click(row)
    expect(row.hasAttribute('aria-expanded')).toBe(false)
    expect(container.querySelector('.security-result-detail')).toBeNull()
    expect(container.querySelector('.security-path-tabs')).toBeNull()
  })

  it.each(['source_only', 'sink_only'] as const)('renders a single-node %s result without fabricating edges', (shape) => {
    const singleNode: AuditReport = {
      summary: 'One isolated endpoint',
      candidates: { candidates: [{
        id: 'isolated', rule_id: 'root-rule', rule_name: 'isolated endpoint', status: shape,
        type: 'custom', rule_type: 'call', locate: 'NODE', query_shape: shape, source_proven: false,
        evidence_status: 'candidate', location: { file_path: 'main.go', line_start: 3, line_end: 4 },
        evidence: [{ role: 'flow', type: 'graph_path', graph_nodes: {
          root: { id: 'root', name: 'Isolated', kind: 'function', file_path: 'main.go', start_line: 3 },
        }, graph_path: { id: 'root-rule:root', node_ids: ['root'], edges: [] } }],
      }] },
    }
    const { container } = render(<SecurityPage status={{ ready: true, report: singleNode }} onReport={vi.fn()} />)
    expect(screen.getByText('isolated endpoint')).toBeTruthy()
    expect(screen.getByText('main.go:3-4')).toBeTruthy()
    expect(container.querySelectorAll('.security-result-row')).toHaveLength(1)
    fireEvent.click(container.querySelector<HTMLElement>('.security-result-row')!)
    expect(container.querySelector('.security-result-detail')).toBeTruthy()
    expect(screen.getAllByText('Isolated').length).toBeGreaterThan(0)
    expect(container.querySelectorAll('.flow-edge-button')).toHaveLength(0)
  })

  it('renders structured security paths and opens the matched rule content', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [] })
    const structuredReport: AuditReport = {
      summary: 'Structured path',
      rules: [{ id: 'id-command-exec', name: 'command-exec', description: 'Command execution rule', severity: 'critical', category: 'command', match: 'call', confirmation_kind: 'data', sinks: ['os/exec.Command'], edge_filters: { kinds: ['calls'] } }],
      candidates: { candidates: [{
        ...report.candidates!.candidates![0],
        evidence: [{
          role: 'propagation', type: 'execution_path', snippet: 'legacy path',
          graph_path: {
            node_ids: ['route', 'handler', 'sink'],
            confidence: 0.9, state: 'resolved',
            edges: [
              { from: 'route', to: 'handler', kind: 'calls', confidence: 0.9, resolution_state: 'resolved' },
              { from: 'handler', to: 'sink', kind: 'calls', confidence: 1, resolution_state: 'resolved' },
            ],
          },
          graph_nodes: {
            route: { id: 'route', name: 'http::GET::/unsafe/dig', kind: 'contract', file_path: 'pkg/router.go', start_line: 21 },
            handler: { id: 'handler', name: 'unsafe.DigHost', kind: 'function', file_path: 'pkg/handler/unsafe/exec.go', start_line: 10, end_line: 27 },
            sink: { id: 'sink', name: 'os/exec.Command', kind: 'function', file_path: 'os/exec' },
          },
        }],
      }] },
    }
    const { container } = render(<SecurityPage status={{ ready: true, report: structuredReport }} onReport={vi.fn()} />)
    expect(Array.from(container.querySelectorAll('.security-results-table th')).map((cell) => cell.textContent)).toEqual([
      'Hazard level', 'Vulnerability type', 'Rule name', 'Rule type', 'Status', 'Query shape', 'Location', 'Vulnerability flow', 'Path', 'Path confidence', 'Actions',
    ])
    await waitFor(() => expect(screen.getByRole('button', { name: 'command-exec' })).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: 'command-exec' }))
    expect(screen.getByRole('dialog').textContent).toContain('os/exec.Command')
    fireEvent.click(screen.getByRole('button', { name: 'YAML' }))
    expect(screen.getByRole('dialog').textContent).toContain('match: call')
    fireEvent.click(screen.getByRole('button', { name: 'JSON' }))
    expect(screen.getByRole('dialog').textContent).toContain('"match": "call"')
    fireEvent.click(screen.getByRole('button', { name: 'Expand paths' }))
    expect(screen.getByRole('button', { name: 'Collapse paths' })).toBeTruthy()
    expect(screen.getByText('http::GET::/unsafe/dig')).toBeTruthy()
    expect(screen.getByText('unsafe.DigHost')).toBeTruthy()
    expect(container.querySelectorAll('.flow-edge-button')).toHaveLength(2)
    expect(screen.getAllByText('90%').length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('100%')).toBeTruthy()
    fireEvent.click(container.querySelector('.security-result-row') as HTMLElement)
    expect(screen.queryByText('http::GET::/unsafe/dig')).toBeNull()
  })

  it('shows result counts in the severity filter', () => {
    render(<SecurityPage status={{ ready: true, report }} onReport={vi.fn()} />)
    fireEvent.click(screen.getByText('Severity (0)'))
    expect(screen.getByText('Critical (1)')).toBeTruthy()
    expect(screen.getByText('Medium (1)')).toBeTruthy()
    expect(screen.getAllByText('High (0)').length).toBeGreaterThanOrEqual(1)
  })

  it('renders rule matches as terminal nodes in the flow path', () => {
    const ruleMatchReport: AuditReport = {
      summary: 'Rule matches',
      candidates: { candidates: [
        {
          ...report.candidates!.candidates![0],
          id: 'code-cf-rule-match', rule_type: 'call', locate: 'CODE',
          evidence: [{
            role: 'propagation', type: 'execution_path', snippet: 'call path',
            graph_path: {
              id: 'path-1', node_ids: ['route', 'handler'],
              edges: [{ from: 'route', to: 'handler', kind: 'calls', confidence: 1, resolution_state: 'resolved' }],
            },
            graph_nodes: {
              route: { id: 'route', name: 'pkg.InitRouter', kind: 'function', file_path: 'router.go', start_line: 10 },
              handler: { id: 'handler', name: 'unsafe.DigHost', kind: 'function', file_path: 'exec.go', start_line: 5 },
            },
          }, {
            role: 'rule_match', type: 'rule_match', path_id: 'path-1', anchor_node_id: 'handler',
            pattern: 'exec\\.Command\\s*\\(', matched_text: 'exec.Command("/bin/sh", cmd)',
            location: { file_path: 'exec.go', line_start: 10 }, snippet: 'exec.Command("/bin/sh", cmd)',
          }],
        },
        {
          ...report.candidates!.candidates![1],
          id: 'regex-rule-match',
          evidence: [{ role: 'rule_match', type: 'rule_match', matched_text: 'md5.Sum(data)', location: { file_path: 'hash.go', line_start: 5 } }],
        },
      ] },
    }
    const { container } = render(<SecurityPage status={{ ready: true, report: ruleMatchReport }} onReport={vi.fn()} />)
    container.querySelectorAll('.security-result-row').forEach((row) => fireEvent.click(row))
    expect(container.querySelectorAll('.rule-match-hop')).toHaveLength(2)
    expect(container.querySelectorAll('.rule-match-hop small')).toHaveLength(2)
    expect(screen.getByText('exec.Command("/bin/sh", cmd)')).toBeTruthy()
    expect(screen.getAllByText('md5.Sum(data)').length).toBeGreaterThanOrEqual(1)
    expect(container.querySelectorAll('.rule-match-hop small')[0].textContent).toContain('exec.go:10')
    expect(container.querySelectorAll('.rule-match-hop small')[1].textContent).toContain('hash.go:5')
    fireEvent.click(screen.getByRole('button', { name: /exec.Command/ }))
    expect(screen.getByText('Pattern')).toBeTruthy()
    expect(screen.getByText('exec\\.Command\\s*\\(')).toBeTruthy()
  })

  it('runs a scan and returns the report', async () => {
    const onReport = vi.fn()
    vi.mocked(runSecurityScan).mockResolvedValue({ report, partial_error: 'one rule skipped' })
    const { rerender } = render(<SecurityPage status={{ ready: true } as Status} onReport={onReport} />)
    fireEvent.click(screen.getByRole('button', { name: 'Run Scan' }))
    await waitFor(() => expect(onReport).toHaveBeenCalledWith(report))
    expect(runSecurityScan).toHaveBeenCalledWith(undefined, 'covered_path_dedup')
    rerender(<SecurityPage status={{ ready: true, report }} onReport={onReport} />)
    expect(screen.queryByRole('alertdialog')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Scan diagnostics (1)' }))
    expect(screen.getByText('Rule execution incomplete')).toBeTruthy()
    expect(screen.queryByText('one rule skipped')).toBeNull()
  })

  it('keeps rule creation in the dedicated management page', () => {
    render(<SecurityPage status={{ ready: true } as Status} onReport={vi.fn()} />)
    expect(screen.queryByRole('button', { name: 'New Rule' })).toBeNull()
  })

  it('scans only the selected rules', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [{ id: 'id-command-injection', name: 'command-injection', description: 'Command execution', severity: 'high', category: 'command', match: 'call', confirmation_kind: 'data', locate: 'CODE' }] })
    vi.mocked(runSecurityScan).mockResolvedValue({ report })
    render(<SecurityPage status={{ ready: true } as Status} onReport={vi.fn()} />)
    await waitFor(() => expect(screen.getByText(/Rule filter \(0\)/)).toBeTruthy())
    fireEvent.click(screen.getByText(/Rule filter \(0\)/))
    expect(screen.getByText(/command-injection.*call.*CODE/)).toBeTruthy()
    fireEvent.click(screen.getByRole('checkbox', { name: /command-injection/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Run Scan' }))
    await waitFor(() => expect(runSecurityScan).toHaveBeenCalledWith(['id-command-injection'], 'covered_path_dedup'))
  })

  it('preserves an explicit empty selection instead of running every rule', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [{ id: 'one', name: 'command-injection', description: 'Command execution', severity: 'high', category: 'command', match: 'call', confirmation_kind: 'data', locate: 'CODE' }] })
    vi.mocked(runSecurityScan).mockResolvedValue({ report })
    render(<SecurityPage status={{ ready: true }} onReport={vi.fn()} />)
    await screen.findByText(/Rule filter \(0\)/)
    fireEvent.click(screen.getByText(/Rule filter \(0\)/))
    const option = screen.getByRole('checkbox', { name: /command-injection/ })
    fireEvent.click(option)
    fireEvent.click(option)
    fireEvent.click(screen.getByRole('button', { name: 'Run Scan' }))
    await waitFor(() => expect(runSecurityScan).toHaveBeenCalledWith([], 'covered_path_dedup'))
  })

  it('preselects a rule sent from rule management without starting a scan', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [{ id: 'target', name: 'command-injection', description: 'Command execution', severity: 'high', category: 'command', match: 'call', confirmation_kind: 'data', locate: 'CODE' }] })
    vi.mocked(runSecurityScan).mockResolvedValue({ report })
    render(<SecurityPage status={{ ready: true } as Status} initialRuleID="target" onReport={vi.fn()} />)
    await waitFor(() => expect(screen.getByText(/Rule filter \(1\)/)).toBeTruthy())
    expect(runSecurityScan).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Run Scan' }))
    await waitFor(() => expect(runSecurityScan).toHaveBeenCalledWith(['target'], 'covered_path_dedup'))
  })

  it('keeps the requested rule until a project becomes ready', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [{ id: 'target', name: 'command-injection', description: 'Command execution', severity: 'high', category: 'command', match: 'call', confirmation_kind: 'data', locate: 'CODE' }] })
    const view = render(<SecurityPage status={{ ready: false } as Status} initialRuleID="target" onReport={vi.fn()} />)
    expect(loadSecurityRules).not.toHaveBeenCalled()
    view.rerender(<SecurityPage status={{ ready: true } as Status} initialRuleID="target" onReport={vi.fn()} />)
    await waitFor(() => expect(screen.getByText(/Rule filter \(1\)/)).toBeTruthy())
    expect(runSecurityScan).not.toHaveBeenCalled()
  })

  it('submits the selected deduplication policy', async () => {
    vi.mocked(runSecurityScan).mockResolvedValue({ report })
    render(<SecurityPage status={{ ready: true } as Status} onReport={vi.fn()} />)
    expect(screen.getByText('Deduplication(Coverage)')).toBeTruthy()
    fireEvent.click(screen.getByRole('radio', { name: /Semantic deduplication/ }))
    expect(screen.getByText('Deduplication(Semantic)')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Run Scan' }))
    await waitFor(() => expect(runSecurityScan).toHaveBeenCalledWith(undefined, 'semantic_dedup'))
  })

  it('closes the deduplication menu after an outside click', () => {
    render(<SecurityPage status={{ ready: true } as Status} onReport={vi.fn()} />)
    const filter = screen.getByText('Deduplication(Coverage)').closest('details') as HTMLDetailsElement
    filter.open = true
    fireEvent.click(document.body)
    expect(filter.open).toBe(false)
  })

  it('submits the node and edge deduplication policy', async () => {
    vi.mocked(runSecurityScan).mockResolvedValue({ report })
    render(<SecurityPage status={{ ready: true } as Status} onReport={vi.fn()} />)
    fireEvent.click(screen.getByRole('radio', { name: /Node\/edge deduplication/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Run Scan' }))
    await waitFor(() => expect(runSecurityScan).toHaveBeenCalledWith(undefined, 'node_edge_dedup'))
  })

  it('filters rule options by mode, locate and language', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [
      { id: 'id-command-go', name: 'command-go', description: 'Go command rule', severity: 'high', category: 'command', match: 'call', confirmation_kind: 'data', locate: 'CODE', languages: ['Go'] },
      { id: 'id-command-java', name: 'command-java', description: 'Java command rule', severity: 'high', category: 'command', match: 'call', confirmation_kind: 'data', locate: 'NODE', languages: ['Java'] },
      { id: 'id-data-go', name: 'data-go', description: 'Go data rule', severity: 'medium', category: 'data', match: 'taint', confirmation_kind: 'data', locate: 'CODE', languages: ['Go'] },
    ] })
    render(<SecurityPage status={{ ready: true } as Status} onReport={vi.fn()} />)
    await waitFor(() => expect(screen.getByText(/Rule filter \(0\)/)).toBeTruthy())
    fireEvent.click(screen.getByText(/Rule filter \(0\)/))
    expect(screen.getByRole('tab', { name: 'Match strategy (0)' }).getAttribute('aria-selected')).toBe('false')
    fireEvent.click(screen.getByText('Match strategy (0)'))
    expect(screen.getByRole('tab', { name: 'Match strategy (0)' }).getAttribute('aria-selected')).toBe('true')
    fireEvent.click(screen.getByRole('checkbox', { name: 'call' }))
    fireEvent.click(screen.getByText('Locate (0)'))
    expect(screen.getByRole('tab', { name: 'Locate (0)' }).getAttribute('aria-selected')).toBe('true')
    fireEvent.click(screen.getByRole('checkbox', { name: 'CODE' }))
    fireEvent.click(screen.getByText('Language (0)'))
    fireEvent.click(screen.getByRole('checkbox', { name: 'Go' }))
    expect(screen.getByRole('checkbox', { name: /command-go/ })).toBeTruthy()
    expect(screen.queryByRole('checkbox', { name: /command-java/ })).toBeNull()
    expect(screen.queryByRole('checkbox', { name: /data-go/ })).toBeNull()
  })

  it('toggles the rule subfilter popover without changing the menu layout', async () => {
    render(<SecurityPage status={{ ready: true } as Status} onReport={vi.fn()} />)
    await waitFor(() => expect(screen.getByText(/Rule filter \(0\)/)).toBeTruthy())
    fireEvent.click(screen.getByText(/Rule filter \(0\)/))
    const modeTab = screen.getByRole('tab', { name: 'Match strategy (0)' })
    fireEvent.click(modeTab)
    expect(screen.getByRole('tabpanel')).toBeTruthy()
    fireEvent.click(modeTab)
    expect(screen.queryByRole('tabpanel')).toBeNull()
    fireEvent.click(modeTab)
    fireEvent.click(screen.getByRole('button', { name: 'Default' }))
    expect(screen.queryByRole('tabpanel')).toBeNull()
  })

  it('adds rules from severity shortcuts without clearing existing selections', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [
      { id: 'id-command-injection', name: 'command-injection', description: 'Command execution', severity: 'high', category: 'command', match: 'call', confirmation_kind: 'data', locate: 'CODE' },
      { id: 'id-weak-hash', name: 'weak-hash', description: 'Weak hash', severity: 'low', category: 'crypto', match: 'direct', confirmation_kind: 'data', locate: 'CODE' },
    ] })
    vi.mocked(runSecurityScan).mockResolvedValue({ report })
    render(<SecurityPage status={{ ready: true } as Status} onReport={vi.fn()} />)
    await waitFor(() => expect(screen.getByText(/Rule filter \(0\)/)).toBeTruthy())
    fireEvent.click(screen.getByText(/Rule filter \(0\)/))
    fireEvent.click(screen.getByRole('button', { name: /^High/ }))
    fireEvent.click(screen.getByRole('button', { name: /^Low/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Run Scan' }))
    await waitFor(() => expect(runSecurityScan).toHaveBeenCalledWith(['id-command-injection', 'id-weak-hash'], 'covered_path_dedup'))
  })

  it('filters rules by mode and toggles a rule by clicking its name', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [
      { id: 'id-command-injection', name: 'command-injection', description: 'Command execution', severity: 'high', category: 'command', match: 'call', confirmation_kind: 'data', locate: 'CODE', sources: ['pkg.InitRouter'], sinks: ['exec\\.Command'], edge_filters: { kinds: ['calls'] }, max_depth: 8 },
      { id: 'id-weak-hash', name: 'weak-hash', description: 'Weak hash', severity: 'low', category: 'crypto', match: 'direct', confirmation_kind: 'data', locate: 'CODE', sinks: ['md5'] },
    ] })
    vi.mocked(runSecurityScan).mockResolvedValue({ report })
    render(<SecurityPage status={{ ready: true } as Status} onReport={vi.fn()} />)
    await waitFor(() => expect(screen.getByText(/Rule filter \(0\)/)).toBeTruthy())
    fireEvent.click(screen.getByText(/Rule filter \(0\)/))
    fireEvent.click(screen.getByText('Match strategy (0)'))
    fireEvent.click(screen.getByRole('checkbox', { name: 'call' }))
    expect(screen.getByRole('checkbox', { name: /command-injection/ })).toBeTruthy()
    expect(screen.queryByRole('checkbox', { name: /weak-hash/ })).toBeNull()
    const ruleCheckbox = screen.getByRole('checkbox', { name: /command-injection/ }) as HTMLInputElement
    fireEvent.click(screen.getByText(/command-injection.*call.*CODE/))
    expect(ruleCheckbox.checked).toBe(true)
    expect(screen.queryByRole('dialog')).toBeNull()
    fireEvent.click(screen.getByText(/command-injection.*call.*CODE/))
    expect(ruleCheckbox.checked).toBe(false)
  })

  it('reports scan failures and handles unloaded projects', async () => {
    vi.mocked(runSecurityScan).mockRejectedValue(new Error('scan failed'))
    const view = render(<SecurityPage status={{ ready: true }} onReport={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Run Scan' }))
    await waitFor(() => expect(screen.getByRole('alertdialog').textContent).toContain('scan failed'))
    view.rerender(<SecurityPage status={{ ready: false }} onReport={vi.fn()} />)
    expect(screen.getByText('No project loaded')).toBeTruthy()
  })
})
