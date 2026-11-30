// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { cancelRuleBatchTests, deleteSecurityRule, getRuleBatchTests, loadSecurityRules, saveSecurityRule, startRuleBatchTests, testSecurityRuleCases, type RuleBatchRun } from '../api'
import { RuleManagementPage } from './rule_management_page'

vi.mock('../api', () => ({ loadSecurityRules: vi.fn(), saveSecurityRule: vi.fn(), deleteSecurityRule: vi.fn(), testSecurityRuleCases: vi.fn(), startRuleBatchTests: vi.fn(), getRuleBatchTests: vi.fn(), cancelRuleBatchTests: vi.fn() }))

beforeEach(() => {
  localStorage.setItem('mgsast.locale', 'en-US')
  sessionStorage.removeItem('mgsast.rules.batch-test-id')
  vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [
    { id: 'base', name: 'Cloud Key', description: 'Detects keys', severity: 'high', category: 'sensitive_data_leak', match: 'direct', confirmation_kind: 'data', locate: 'CODE', sinks: ['key'], origin: 'user', revision: 'r0', created_at: '2026-09-23T08:00:00Z', updated_at: '2026-09-24T08:00:00Z' },
    { id: 'custom', name: 'Command Test', description: 'Commands', severity: 'high', category: 'command_injection', match: 'call', confirmation_kind: 'data', locate: 'NODE', sinks: ['exec'], origin: 'user', revision: 'r1', test_cases: [{ name: 'detect', expect: 'match', files: [{ path: 'main.go', content: 'exec()' }] }] },
  ], severities: ['critical', 'high', 'medium', 'low', 'info'] })
})
afterEach(() => { cleanup(); vi.clearAllMocks() })

describe('RuleManagementPage', () => {
  it('batch tests every filtered rule across pages and shows progress and cancellation', async () => {
    const matching = Array.from({ length: 26 }, (_, index) => ({ id: `batch-${index}`, name: `Batch rule ${index}`, revision: `rev-${index}`, description: '', severity: 'high', category: 'test', match: 'direct', confirmation_kind: 'data', test_cases: [{ name: 'sample', expect: 'match' as const, files: [{ path: 'sample.ini', content: 'key' }] }] }))
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [...matching, { id: 'excluded', name: 'Different rule', revision: 'other', description: '', severity: 'high', category: 'test', match: 'direct', confirmation_kind: 'data' }] })
    const running: RuleBatchRun = { id: 'run-1', state: 'running', started_at: '2026-09-24T08:00:00Z', workers: 4, elapsed_ms: 10_000, estimated_total_ms: 100_000, counts: { total: 26, completed: 1, passed: 1, failed: 0, error: 0, skipped: 0, canceled: 0 }, results: matching.map((rule, index) => ({ id: rule.id, name: rule.name, revision: rule.revision, status: index === 0 ? 'passed' : 'pending', ...(index === 0 ? { report: { rule_name: rule.name, passed: true, duration_ms: 1_000, cases: [{ name: 'sample', expect: 'match', matched: true, passed: true, finding_count: 1 }] } } : {}) })) }
    vi.mocked(startRuleBatchTests).mockResolvedValue(running)
    vi.mocked(getRuleBatchTests).mockResolvedValue(running)
    vi.mocked(cancelRuleBatchTests).mockResolvedValue({ ...running, state: 'cancelling' })
    render(<RuleManagementPage onRun={vi.fn()} />)
    await waitFor(() => expect(screen.getByText('Batch rule 0')).toBeTruthy())
    fireEvent.change(screen.getByLabelText('Search rules'), { target: { value: 'Batch rule' } })
    expect(screen.getAllByRole('row')).toHaveLength(26)
    fireEvent.click(screen.getByRole('button', { name: 'Batch test (26)' }))
    await waitFor(() => expect(startRuleBatchTests).toHaveBeenCalledWith([...matching].sort((left, right) => left.name.localeCompare(right.name, 'en-US')).map((rule) => ({ id: rule.id, revision: rule.revision }))))
    const dialog = screen.getByRole('dialog', { name: 'Batch test results' })
    expect(within(dialog).getByText('1 / 26 rules completed')).toBeTruthy()
    expect(within(dialog).getByText('Elapsed / estimated total: 10s/100s')).toBeTruthy()
    expect(within(dialog).getByText(/Estimated remaining: 90s/)).toBeTruthy()
    fireEvent.click(within(dialog).getByText('Batch rule 0'))
    expect(dialog.textContent).toContain('Expected: match')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Stop test' }))
    await waitFor(() => expect(cancelRuleBatchTests).toHaveBeenCalledWith('run-1'))
  })

  it('shows known edge kinds in the editor without a loaded project', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [], edge_kinds: ['calls', 'value_flow'], languages: ['go', 'python'], severities: ['critical', 'high', 'medium', 'low', 'info'] })
    render(<RuleManagementPage onRun={vi.fn()} />)
    await waitFor(() => expect(loadSecurityRules).toHaveBeenCalled())
    fireEvent.click(screen.getByRole('button', { name: 'New Rule' }))
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).queryByRole('button', { name: 'Clear languages' })).toBeNull()
    fireEvent.click(within(dialog).getByRole('button', { name: 'Languages: show options' }))
    expect(screen.getByRole('option', { name: 'go' })).toBeTruthy()
    fireEvent.click(within(dialog).getByRole('button', { name: 'Languages: show options' }))
    fireEvent.click(screen.getByRole('button', { name: 'Advanced configuration' }))
    fireEvent.click(screen.getByRole('button', { name: 'Edge kinds: show options' }))
    expect(screen.getByRole('option', { name: 'calls' })).toBeTruthy()
    expect(screen.getByRole('option', { name: 'value_flow' })).toBeTruthy()
  })

  it('shows all-rule severity totals even when the table is filtered', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [
      { id: 'critical', name: 'Critical rule', description: '', severity: 'critical', category: 'test', match: 'direct', confirmation_kind: 'data' },
      { id: 'high', name: 'High rule', description: '', severity: 'HIGH', category: 'test', match: 'direct', confirmation_kind: 'data' },
      { id: 'medium', name: 'Medium rule', description: '', severity: 'medium', category: 'test', match: 'direct', confirmation_kind: 'data' },
      { id: 'low', name: 'Low rule', description: '', severity: 'low', category: 'test', match: 'direct', confirmation_kind: 'data' },
      { id: 'info', name: 'Info rule', description: '', severity: 'info', category: 'test', match: 'direct', confirmation_kind: 'data' },
      { id: 'unknown', name: 'Unknown rule', description: '', severity: 'legacy', category: 'test', match: 'direct', confirmation_kind: 'data' },
    ], severities: ['critical', 'high', 'medium', 'low', 'info'] })
    render(<RuleManagementPage onRun={vi.fn()} />)
    const metricValue = (label: string) => Array.from(document.querySelectorAll('.rule-management-metrics .metric')).find((metric) => metric.querySelector('.metric-label')?.textContent === label)?.querySelector('strong')?.textContent
    await waitFor(() => expect(metricValue('Total rules')).toBe('6'))
    expect(metricValue('Critical')).toBe('1')
    expect(metricValue('High')).toBe('1')
    expect(metricValue('Medium')).toBe('1')
    expect(metricValue('Low')).toBe('1')
    expect(metricValue('Info')).toBe('1')
    expect(document.querySelectorAll('.rule-management-metrics .metric')).toHaveLength(6)
    const listedNames = () => Array.from(document.querySelectorAll('.rule-management-table tbody tr td:nth-child(2)')).map((cell) => cell.textContent)
    fireEvent.click(screen.getByRole('button', { name: 'Vulnerability severity' }))
    expect(listedNames()).toEqual(['Critical rule', 'High rule', 'Medium rule', 'Low rule', 'Info rule', 'Unknown rule'])
    expect(screen.getByRole('columnheader', { name: 'Vulnerability severity' }).getAttribute('aria-sort')).toBe('ascending')
    fireEvent.click(screen.getByRole('button', { name: 'Vulnerability severity' }))
    expect(listedNames()).toEqual(['Unknown rule', 'Info rule', 'Low rule', 'Medium rule', 'High rule', 'Critical rule'])
    const [categoryFilter, severityFilter] = document.querySelectorAll('.rule-management-filters .rule-filter-select')
    expect(within(categoryFilter as HTMLElement).getByRole('checkbox', { name: 'All vulnerabilities (6)' })).toBeTruthy()
    expect(within(severityFilter as HTMLElement).getByRole('checkbox', { name: 'All severities (6)' })).toBeTruthy()
    expect(within(severityFilter as HTMLElement).getByRole('checkbox', { name: 'Info (1)' })).toBeTruthy()
    fireEvent.click(within(severityFilter as HTMLElement).getByRole('checkbox', { name: 'Info (1)' }))
    expect(listedNames()).toEqual(['Info rule'])
    fireEvent.click(within(severityFilter as HTMLElement).getByRole('checkbox', { name: 'Other (1)' }))
    expect(listedNames()).toEqual(['Unknown rule', 'Info rule'])
    fireEvent.click(within(severityFilter as HTMLElement).getByRole('checkbox', { name: 'All severities (6)' }))
    fireEvent.change(screen.getByLabelText('Search rules'), { target: { value: 'Critical rule' } })
    expect(screen.queryByText('High rule')).toBeNull()
    expect(within(severityFilter as HTMLElement).getByRole('checkbox', { name: 'Info (1)' })).toBeTruthy()
    expect(metricValue('Total rules')).toBe('6')
  })

  it('combines checkbox filters across groups and keeps candidate counts global', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [
      { id: 'a', name: 'Go CF', description: '', severity: 'high', category: 'command', match: 'call', confirmation_kind: 'data', languages: ['go'], test_cases: [{ name: 'case', expect: 'match', files: [] }] },
      { id: 'b', name: 'Python CF', description: '', severity: 'medium', category: 'command', match: 'call', confirmation_kind: 'data', languages: ['python'] },
      { id: 'c', name: 'Go NONE', description: '', severity: 'high', category: 'crypto', match: 'direct', confirmation_kind: 'data', languages: ['go'] },
    ], severities: ['critical', 'high', 'medium', 'low', 'info'] })
    render(<RuleManagementPage onRun={vi.fn()} />)
    await waitFor(() => expect(screen.getByText('Go CF')).toBeTruthy())
    const filters = Array.from(document.querySelectorAll<HTMLElement>('.rule-management-filters .rule-filter-select'))
    const names = () => Array.from(document.querySelectorAll('.rule-management-table tbody tr td:nth-child(2)')).map((cell) => cell.textContent)
    expect(filters).toHaveLength(5)
    expect(within(filters[0]).getByRole('checkbox', { name: 'command (2)' })).toBeTruthy()
    expect(within(filters[1]).getByRole('checkbox', { name: 'High (2)' })).toBeTruthy()
    expect(within(filters[2]).getByRole('checkbox', { name: 'call (2)' })).toBeTruthy()
    expect(within(filters[3]).getByRole('checkbox', { name: 'go (2)' })).toBeTruthy()
    expect(within(filters[4]).getByRole('checkbox', { name: 'Has cases (1)' })).toBeTruthy()
    fireEvent.click(within(filters[0]).getByRole('checkbox', { name: 'command (2)' }))
    fireEvent.click(within(filters[0]).getByRole('checkbox', { name: 'crypto (1)' }))
    fireEvent.click(within(filters[1]).getByRole('checkbox', { name: 'High (2)' }))
    expect(names()).toEqual(['Go CF', 'Go NONE'])
    fireEvent.click(within(filters[2]).getByRole('checkbox', { name: 'call (2)' }))
    fireEvent.click(within(filters[3]).getByRole('checkbox', { name: 'go (2)' }))
    fireEvent.click(within(filters[4]).getByRole('checkbox', { name: 'Has cases (1)' }))
    expect(names()).toEqual(['Go CF'])
    expect(within(filters[0]).getByRole('checkbox', { name: 'crypto (1)' })).toBeTruthy()
    fireEvent.click(within(filters[4]).getByRole('checkbox', { name: 'All cases (3)' }))
    expect(names()).toEqual(['Go CF'])
  })

  it('shows a table and exposes view, edit, test, run, and delete actions', async () => {
    const onRun = vi.fn()
    vi.mocked(testSecurityRuleCases).mockResolvedValue({ rule_name: 'Command Test', passed: true, duration_ms: 3_100, cases: [{ name: 'detect', expect: 'match', matched: true, passed: true, finding_count: 1 }] })
    render(<RuleManagementPage onRun={onRun} />)
    await waitFor(() => expect(screen.getByText('Cloud Key')).toBeTruthy())
    expect(screen.getByRole('columnheader', { name: 'No.' })).toBeTruthy()
    expect(screen.queryByRole('columnheader', { name: 'Created' })).toBeNull()
    expect(screen.queryByRole('columnheader', { name: 'Modified' })).toBeNull()
    expect(screen.getByRole('columnheader', { name: 'Vulnerability severity' })).toBeTruthy()
    const headers = screen.getAllByRole('columnheader')
    expect(headers[2].getAttribute('aria-label')).toBe('Vulnerability severity')
    expect(headers[3].getAttribute('aria-label')).toBe('Vulnerability description')
    fireEvent.change(screen.getByLabelText('Search rules'), { target: { value: 'command' } })
    expect(screen.queryByText('Cloud Key')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'View' }))
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(screen.getByRole('complementary', { name: 'Rule details' }).textContent).toContain('Command Test')
    expect(screen.getByRole('complementary', { name: 'Rule details' }).textContent).toContain('Modified')
    expect(screen.getAllByText('Command Test')[0].closest('tr')?.className).toContain('active')
    expect(screen.getByRole('button', { name: 'Edit' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Delete' })).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Run' }))
    expect(onRun).toHaveBeenCalledWith('custom')
    fireEvent.click(screen.getByRole('button', { name: 'Test' }))
    await waitFor(() => expect(testSecurityRuleCases).toHaveBeenCalled())
    expect(screen.getByRole('status').textContent).toContain('detect')
    expect(screen.getByRole('status').textContent).toContain('Test duration: 4s')
  })

  it('opens the detail panel again when View is clicked after collapsing it', async () => {
    render(<RuleManagementPage onRun={vi.fn()} />)
    await waitFor(() => expect(screen.getByText('Cloud Key')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: 'Collapse detail panel' }))
    expect(document.querySelector('.rule-management-layout')?.className).toContain('detail-panel-collapsed')
    fireEvent.click(screen.getAllByRole('button', { name: 'View' })[0])
    expect(document.querySelector('.rule-management-layout')?.className).not.toContain('detail-panel-collapsed')
    expect(screen.getByRole('complementary', { name: 'Rule details' }).textContent).toContain('Cloud Key')
  })

  it('paginates 25 rules and sorts both visible data columns', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: Array.from({ length: 73 }, (_, index) => ({
      id: `rule-${index}`, name: `Rule ${String(index).padStart(2, '0')}`, description: `Description ${String(index).padStart(2, '0')}`,
      severity: 'high', category: 'test', match: 'direct', confirmation_kind: 'data', locate: 'CODE', sinks: ['secret'],
      updated_at: new Date(Date.UTC(2026, 0, index + 1)).toISOString(),
    })), severities: ['critical', 'high', 'medium', 'low', 'info'] })
    render(<RuleManagementPage onRun={vi.fn()} />)
    await waitFor(() => expect(screen.getByText('Rule 00')).toBeTruthy())
    expect(screen.getAllByRole('row')).toHaveLength(26)
    expect(screen.getByLabelText('Rows per page')).toHaveProperty('value', '25')
    fireEvent.click(screen.getByRole('button', { name: 'Next page' }))
    expect(screen.getByText('Rule 25')).toBeTruthy()
    expect(screen.queryByText('Rule 00')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Rule name' }))
    expect(screen.getByText('Rule 72')).toBeTruthy()
    expect(screen.getByRole('columnheader', { name: 'Rule name' }).getAttribute('aria-sort')).toBe('descending')
    fireEvent.click(screen.getByRole('button', { name: 'Vulnerability description' }))
    expect(screen.getByText('Rule 00')).toBeTruthy()
  })

  it('requires confirmation before deleting the named rule', async () => {
    render(<RuleManagementPage onRun={vi.fn()} />)
    await waitFor(() => expect(screen.getByText('Cloud Key')).toBeTruthy())
    fireEvent.click(screen.getAllByRole('button', { name: 'Delete' })[0])
    const dialog = screen.getByRole('dialog', { name: 'Delete rule' })
    expect(dialog.textContent).toContain('Cloud Key')
    expect(deleteSecurityRule).not.toHaveBeenCalled()
    fireEvent.click(within(dialog).getAllByRole('button', { name: 'Cancel' })[1])
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(deleteSecurityRule).not.toHaveBeenCalled()
    fireEvent.click(screen.getAllByRole('button', { name: 'Delete' })[0])
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(deleteSecurityRule).toHaveBeenCalledWith(expect.objectContaining({ id: 'base' })))
  })

  it('creates a rule in a dialog and returns to the table after save', async () => {
    vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [], severities: ['critical', 'high', 'medium', 'low', 'info'] })
    vi.mocked(testSecurityRuleCases).mockResolvedValue({ rule_name: 'New secret', passed: true, duration_ms: 700, cases: [{ name: 'case-1', expect: 'match', matched: true, passed: true, finding_count: 1 }] })
    vi.mocked(saveSecurityRule).mockResolvedValue({ entry: { rule: { id: 'new-id', name: 'New secret', description: 'Detects secret', severity: 'high', category: 'custom', match: 'direct', confirmation_kind: 'data', locate: 'CODE', sinks: ['secret'], test_cases: [], created_at: '2026-09-24T08:00:00Z', updated_at: '2026-09-24T08:00:00Z' }, origin: 'user', revision: 'rev' } })
    render(<RuleManagementPage onRun={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'New Rule' }))
    expect(screen.getByRole('dialog')).toBeTruthy()
    fireEvent.change(within(screen.getByRole('dialog')).getByLabelText(/Rule name/), { target: { value: 'New secret' } })
    fireEvent.change(within(screen.getByRole('dialog')).getByLabelText(/Description/), { target: { value: 'Detects secret' } })
    fireEvent.change(within(screen.getByRole('dialog')).getByRole('combobox', { name: /Category/ }), { target: { value: 'disclosure.secret' } })
    fireEvent.change(within(screen.getByRole('dialog')).getByLabelText(/Sinks/), { target: { value: 'secret' } })
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: /Test configuration/ }))
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Add test case' }))
    fireEvent.change(within(screen.getByRole('dialog')).getByLabelText('Test file path'), { target: { value: 'config.ini' } })
    fireEvent.change(within(screen.getByRole('dialog')).getByLabelText('Test file content'), { target: { value: 'secret' } })
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Test Scan' }))
    await waitFor(() => expect(testSecurityRuleCases).toHaveBeenCalledWith(expect.objectContaining({ test_cases: [expect.objectContaining({ files: [{ path: 'config.ini', content: 'secret' }] })] }), undefined))
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saveSecurityRule).toHaveBeenCalledWith(expect.objectContaining({ languages: [], test_cases: [expect.any(Object)] })))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })
})
