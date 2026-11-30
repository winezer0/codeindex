// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import type { SecurityRule } from '../features/audit/types'
import { SecurityRuleEditor } from './security_rule_editor'

afterEach(cleanup)

const validRule: SecurityRule = {
  name: 'Cloud key', description: 'Detect cloud keys', severity: 'high', category: 'sensitive_data_leak',
  match: 'direct', confirmation_kind: 'data', locate: 'CODE', languages: [], suffixes: [], sources: [], sinks: ['access_key'], max_depth: 8,
}

function renderEditor(rule: SecurityRule, onSave = vi.fn(), categoryContracts: Record<string, string[]> = {}) {
  return render(<SecurityRuleEditor categoryContracts={categoryContracts} busy={false} edgeKindOptions={[]} languageOptions={['go']} severityOptions={['critical', 'high', 'medium', 'low', 'info']} rule={rule} onChange={vi.fn()} onClose={vi.fn()} onScan={vi.fn()} onSave={onSave} title="Edit rule" showTitle={false} />)
}

describe('SecurityRuleEditor sections', () => {
  it.each(['', 'auto', 'invalid'])('rejects an unsupported confirmation kind %s without defaulting', (confirmation_kind) => {
    const onSave = vi.fn()
    renderEditor({ ...validRule, confirmation_kind }, onSave)
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onSave).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Confirmation kind' }))
  })

  it('describes the required confirmation contract and saves only the new field', () => {
    const onSave = vi.fn()
    renderEditor(validRule, onSave)
    const control = screen.getByRole('combobox', { name: 'Confirmation kind' })
    expect(control).toHaveProperty('required', true)
    expect(document.getElementById(control.getAttribute('aria-describedby')!)?.textContent).toBe('Required. Select the evidence contract for confirmation, independently of the match strategy.')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ confirmation_kind: 'data' }))
    expect(onSave.mock.calls[0][0]).not.toHaveProperty('verify')
  })
  it.each(['resource', 'state'] as const)('preserves allowed %s selection for the same category', (confirmation_kind) => {
    const onSave = vi.fn()
    const rule = { ...validRule, category: 'resource.lifecycle', confirmation_kind }
    renderEditor(rule, onSave, { 'resource.lifecycle': ['resource', 'state'] })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ category: 'resource.lifecycle', confirmation_kind }))
  })

  it('blocks a verification kind outside the category allowlist', () => {
    const onSave = vi.fn()
    renderEditor({ ...validRule, category: 'resource.lifecycle', confirmation_kind: 'data' }, onSave, { 'resource.lifecycle': ['resource', 'state'] })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onSave).not.toHaveBeenCalled()
  })

  it('exposes separate match and verification choices without tag controls', () => {
    renderEditor(validRule)
    expect(Array.from((screen.getByRole('combobox', { name: /Match strategy/ }) as HTMLSelectElement).options).map((option) => option.value)).toEqual(['direct', 'call', 'taint'])
    expect(Array.from((screen.getByRole('combobox', { name: /Confirmation kind/ }) as HTMLSelectElement).options).map((option) => option.value)).toEqual(['data', 'call', 'state', 'resource', 'config', 'secret'])
    fireEvent.click(screen.getByRole('button', { name: 'Advanced configuration' }))
    expect(screen.queryByLabelText(/Tags/)).toBeNull()
  })

  it('preserves shared fixture references when saving an edited rule', () => {
    const onSave = vi.fn()
    const fixture = 'vulndemo/others/rule-audit-obligations/operations.go'
    renderEditor({ ...validRule, test_cases: [{ name: 'sample', expect: 'match', files: [{ path: 'operations.go', content: '', fixture }] }] }, onSave)
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ test_cases: [expect.objectContaining({ files: [{ path: 'operations.go', content: '', fixture }] })] }))
  })
  it('starts compact and reveals advanced fields only when expanded', () => {
    const onSave = vi.fn()
    renderEditor(validRule, onSave)
    expect(screen.getByRole('button', { name: 'Basic configuration' }).getAttribute('aria-expanded')).toBe('true')
    expect(screen.getByRole('button', { name: 'Advanced configuration' }).getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByLabelText('Max depth')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Advanced configuration' }))
    expect(screen.getByLabelText('Max depth')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ name: 'Cloud key', sinks: ['access_key'] }))
  })

  it('expands and focuses the section containing an invalid field', () => {
    const onSave = vi.fn()
    renderEditor({ ...validRule, name: '' }, onSave)
    fireEvent.click(screen.getByRole('button', { name: 'Basic configuration' }))
    expect(screen.queryByLabelText(/Rule name/)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(screen.getByRole('button', { name: 'Basic configuration' }).getAttribute('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(screen.getByLabelText(/Rule name/))
    expect(onSave).not.toHaveBeenCalled()
  })

  it('opens invalid test cases and focuses the missing file path', () => {
    const onSave = vi.fn()
    renderEditor({ ...validRule, test_cases: [{ name: 'detect', expect: 'match', files: [{ path: '', content: 'key' }] }] }, onSave)
    expect(screen.getByRole('button', { name: /Test configuration/ }).getAttribute('aria-expanded')).toBe('true')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(document.activeElement).toBe(screen.getByLabelText('Test file path'))
    expect(onSave).not.toHaveBeenCalled()
  })

  it('keeps existing test cases compact and expands them individually', () => {
    renderEditor({ ...validRule, test_cases: [
      { name: 'detect', expect: 'match', files: [{ path: 'main.go', content: 'key' }] },
      { name: 'ignore', expect: 'no_match', files: [{ path: 'safe.go', content: 'safe' }] },
    ] })
    fireEvent.click(screen.getByRole('button', { name: /Test configuration/ }))
    expect(screen.queryByLabelText('Test file content')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /detect · match/ }))
    expect(screen.getByLabelText('Test file content')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: /ignore · no_match/ }))
    expect(screen.getByLabelText('Test file content')).toHaveProperty('value', 'safe')
  })

  it('reveals a completed test result inside test configuration', () => {
    const props = { busy: false, edgeKindOptions: [], languageOptions: ['go'], severityOptions: ['critical', 'high', 'medium', 'low', 'info'], rule: validRule, onChange: vi.fn(), onClose: vi.fn(), onScan: vi.fn(), onSave: vi.fn(), title: 'Edit rule', showTitle: false }
    const view = render(<SecurityRuleEditor {...props} />)
    expect(screen.getByRole('button', { name: /Test configuration/ }).getAttribute('aria-expanded')).toBe('false')
    view.rerender(<SecurityRuleEditor {...props} testResult={<div role="status">Sample passed</div>} />)
    expect(screen.getByRole('button', { name: /Test configuration/ }).getAttribute('aria-expanded')).toBe('true')
    expect(screen.getByRole('status').textContent).toBe('Sample passed')
  })

  it('shows the compact language clear action only when languages are selected', () => {
    const onChange = vi.fn()
    const props = { busy: false, edgeKindOptions: [], languageOptions: ['go'], severityOptions: ['critical', 'high', 'medium', 'low', 'info'], onChange, onClose: vi.fn(), onScan: vi.fn(), onSave: vi.fn(), title: 'Edit rule', showTitle: false }
    const view = render(<SecurityRuleEditor {...props} rule={validRule} />)
    expect(screen.queryByRole('button', { name: 'Clear languages' })).toBeNull()
    view.rerender(<SecurityRuleEditor {...props} rule={{ ...validRule, languages: ['go'] }} />)
    const clear = screen.getByRole('button', { name: 'Clear languages' })
    expect(clear.textContent).toBe('Clear')
    expect(clear.closest('.security-rule-multi-heading')).toBeTruthy()
    fireEvent.click(clear)
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ languages: [] }))
  })
})
