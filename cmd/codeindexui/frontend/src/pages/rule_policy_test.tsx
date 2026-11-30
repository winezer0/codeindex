// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { loadSecurityRules, saveSecurityRule } from '../rules/api'
import { loadBuiltinRule, saveRulePolicy } from '../rules/features/audit/api'
import { RuleManagementPage } from '../rules/pages/rule_management_page'
import type { SecurityRule } from '../rules/features/audit/types'

vi.mock('../rules/api', () => ({ loadSecurityRules: vi.fn(), saveSecurityRule: vi.fn(), deleteSecurityRule: vi.fn(), testSecurityRuleCases: vi.fn(), startRuleBatchTests: vi.fn(), getRuleBatchTests: vi.fn(), cancelRuleBatchTests: vi.fn() }))
vi.mock('../rules/features/audit/api', () => ({ loadBuiltinRule: vi.fn(), saveRulePolicy: vi.fn() }))

const policy = { builtin_enabled: true, disabled_ids: [], revision: 'config-revision' }
const builtin: SecurityRule = { id: 'one', name: 'Same name', description: 'Original', severity: 'high', category: 'custom', match: 'direct', confirmation_kind: 'secret', locate: 'CODE', sinks: ['secret'], origin: 'builtin', revision: 'original' }

beforeEach(() => {
  localStorage.setItem('mgsast.locale', 'en-US')
  vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [builtin], policy })
  vi.mocked(saveRulePolicy).mockImplementation(async (next) => next)
})
afterEach(() => { cleanup(); vi.clearAllMocks(); localStorage.clear(); sessionStorage.clear() })

it('keeps the codeindex policy in its toolbar and reveals details only after selection', async () => {
  render(<RuleManagementPage codeindexLayout />)
  const toggle = await screen.findByRole('button', { name: 'Disable built-in rules' })
  expect(toggle.closest('.rule-management-heading-actions')).not.toBeNull()
  expect(toggle.closest('.rule-management-filters')).not.toBeNull()
  expect(document.querySelector('.page-heading .rule-management-heading-actions')).toBeNull()
  expect(document.querySelector('.rule-management-filters > span')).toBeNull()
  const table = screen.getByRole('table', { name: 'Rule Management' })
  expect(within(table).getAllByRole('columnheader').map((cell) => cell.textContent)).toEqual(['No.', 'Rule name', 'Location', 'Vulnerability severity', 'Vulnerability description', 'Actions'])
  const cells = within(within(table).getAllByRole('row')[1]).getAllByRole('cell')
  expect(cells[1].textContent).toBe('Same name')
  expect(cells[2].textContent).toBe('builtin')
  expect(screen.queryByRole('button', { name: 'Create replacement' })).toBeNull()
  expect(screen.queryByRole('button', { name: 'Copy as new rule' })).toBeNull()
  expect(toggle.getAttribute('title')).toBe('Applies to rule selection for future scans. Existing results are unchanged.')
  const layout = document.querySelector('.rule-management-layout')!
  expect(layout.classList.contains('rule-no-selection')).toBe(true)
  expect(layout.classList.contains('detail-panel-pinned')).toBe(false)
  fireEvent.click(screen.getByRole('button', { name: 'View' }))
  await waitFor(() => expect(layout.classList.contains('rule-no-selection')).toBe(false))
  fireEvent.click(toggle)
  await waitFor(() => expect(saveRulePolicy).toHaveBeenCalledWith({ ...policy, builtin_enabled: false }))
  await waitFor(() => expect((screen.getByRole('button', { name: 'Edit' }) as HTMLButtonElement).disabled).toBe(false))
  fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
  expect(within(screen.getByRole('dialog')).getByText('Editing note: Built-in rules: save a user version with the same ID to replace the active definition; the original is retained. User rules: update the current rule.').className).toBe('modal-description')
  const id = within(screen.getByRole('dialog')).getByLabelText('ID') as HTMLInputElement
  expect(id.value).toBe('one')
  expect(id.readOnly).toBe(false)
})

it('persists the source switch and individual disabled IDs with their configuration revision', async () => {
  render(<RuleManagementPage />)
  const toggle = await screen.findByRole('checkbox', { name: 'Enable built-in rules' })
  fireEvent.click(toggle)
  await waitFor(() => expect(saveRulePolicy).toHaveBeenCalledWith({ ...policy, builtin_enabled: false }))
  await waitFor(() => expect(screen.getByRole('button', { name: 'Disable' }).hasAttribute('disabled')).toBe(false))
  fireEvent.click(screen.getByRole('button', { name: 'Disable' }))
  await waitFor(() => expect(saveRulePolicy).toHaveBeenCalledWith({ ...policy, disabled_ids: ['one'] }))
})

it('enables built-in rules without changing individual rule settings', async () => {
  const disabledPolicy = { ...policy, builtin_enabled: false, disabled_ids: ['one', 'user-rule'] }
  vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [builtin], policy: disabledPolicy })
  render(<RuleManagementPage codeindexLayout />)
  fireEvent.click(await screen.findByRole('button', { name: 'Enable built-in rules' }))
  await waitFor(() => expect(saveRulePolicy).toHaveBeenCalledWith({ ...disabledPolicy, builtin_enabled: true }))
})

it('protects the embedded definition and keeps its ID fixed when creating a replacement', async () => {
  render(<RuleManagementPage />)
  await screen.findByText('Same name')
  expect(screen.getByRole('button', { name: 'Delete' }).hasAttribute('disabled')).toBe(true)
  expect(screen.queryByRole('button', { name: 'Run Rule' })).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Create replacement' }))
  const id = within(screen.getByRole('dialog')).getByLabelText('ID') as HTMLInputElement
  expect(id.value).toBe('one')
  expect(id.readOnly).toBe(true)
})

it('copies a definition as an independent editable ID while preserving its content', async () => {
  render(<RuleManagementPage />)
  fireEvent.click(await screen.findByRole('button', { name: 'Copy as new rule' }))
  const dialog = screen.getByRole('dialog')
  const id = within(dialog).getByLabelText('ID') as HTMLInputElement
  expect(id.value).toBe('')
  expect(id.readOnly).toBe(false)
  fireEvent.change(id, { target: { value: 'independent' } })
  expect(id.value).toBe('independent')
  expect((within(dialog).getByLabelText(/Description/) as HTMLTextAreaElement).value).toBe('Original')
})

it('keeps same-name IDs separate and warns before restoring an overridden default', async () => {
  const replacement = { ...builtin, origin: 'user' as const, overridden: true, builtin_changed: true, revision: 'user-revision' }
  vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [replacement, { ...builtin, id: 'two' }], policy })
  vi.mocked(loadBuiltinRule).mockResolvedValue({ entry: { rule: builtin, origin: 'builtin', revision: 'original' } })
  render(<RuleManagementPage />)
  await waitFor(() => expect(screen.getAllByText('Same name')).toHaveLength(2))
  fireEvent.click(screen.getByRole('button', { name: 'View built-in original' }))
  await waitFor(() => expect(loadBuiltinRule).toHaveBeenCalledWith('one'))
  expect(within(screen.getByRole('dialog')).queryByLabelText('ID')).toBeNull()
  fireEvent.keyDown(document, { key: 'Escape' })
  fireEvent.click(screen.getByRole('button', { name: 'Delete replacement' }))
  expect(screen.getByText(/The built-in definition will be restored/)).toBeTruthy()
})

it('uses one delete action and explains restoration for a codeindex replacement', async () => {
  vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [{ ...builtin, origin: 'user', overridden: true }], policy })
  render(<RuleManagementPage codeindexLayout />)
  await screen.findByText('Same name')
  expect(screen.queryByRole('button', { name: 'View built-in original' })).toBeNull()
  expect(screen.queryByRole('button', { name: 'Delete replacement' })).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Delete' }))
  expect(screen.getByText(/This rule is a user replacement for a built-in rule/).textContent).toContain('The built-in original is retained and becomes available according to the built-in rule switch and individual disabled settings.')
})

it('filters built-in and user rules including user replacements by location', async () => {
  vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [builtin, { ...builtin, id: 'custom', name: 'User replacement', origin: 'user', overridden: true }], policy })
  render(<RuleManagementPage codeindexLayout />)
  await screen.findByText('Same name')
  expect(Array.from(document.querySelectorAll('.rule-management-filters summary')).map((item) => item.textContent)).toEqual(['All rule locations (2)', 'All vulnerability types (2)', 'All severities (2)', 'All match strategies (2)', 'All languages (2)', 'All test case statuses (2)'])
  fireEvent.click(screen.getByRole('checkbox', { name: 'user (1)' }))
  expect(screen.queryByText('Same name')).toBeNull()
  expect(screen.getByText('User replacement')).toBeTruthy()
  fireEvent.click(screen.getByRole('checkbox', { name: 'builtin (1)' }))
  expect(screen.getByText('Same name')).toBeTruthy()
  expect(screen.getByText('User replacement')).toBeTruthy()
})

it.each(['fresh-id', 'taken-id', 'invalid.id', 'one'])('handles edited ID %s without replacing another rule', async (newID) => {
  const original = { ...builtin, suffixes: ['.conf'] }
  vi.mocked(loadSecurityRules).mockResolvedValue({ rules: [original, { ...original, id: 'taken-id', name: 'Other rule', origin: 'user' }], policy })
  vi.mocked(saveSecurityRule).mockResolvedValue({ entry: { rule: { ...original, id: newID }, origin: 'user', revision: 'saved' } })
  render(<RuleManagementPage codeindexLayout />)
  await screen.findByText('Same name')
  fireEvent.click(within(screen.getAllByRole('row').find((row) => row.textContent?.includes('Same name'))!).getByRole('button', { name: 'Edit' }))
  const dialog = screen.getByRole('dialog')
  const id = within(dialog).getByLabelText('ID')
  fireEvent.change(id, { target: { value: 'temporary-id' } })
  expect(within(dialog).getByRole('button', { name: 'Save as new rule' })).toBeTruthy()
  fireEvent.change(id, { target: { value: newID } })
  fireEvent.click(within(dialog).getByRole('button', { name: newID === 'one' ? 'Save' : 'Save as new rule' }))
  if (newID === 'taken-id' || newID === 'invalid.id') {
    await screen.findByText(newID === 'taken-id' ? 'This ID is already used by a built-in or user rule. Choose a new ID.' : 'ID must start with a letter or digit and contain only letters, digits, underscores or hyphens, with 1–128 characters.')
    expect(saveSecurityRule).not.toHaveBeenCalled()
  } else {
    await waitFor(() => expect(saveSecurityRule).toHaveBeenCalledTimes(1))
    expect(saveSecurityRule).toHaveBeenCalledWith(expect.objectContaining({ id: newID, revision: newID === 'one' ? original.revision : undefined, origin: newID === 'one' ? 'builtin' : undefined, sinks: original.sinks }))
  }
})
