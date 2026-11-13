// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { SecurityDiagnosticsDialog } from '../rules/pages/security_diagnostics_dialog'
import { I18nProvider } from '../rules/i18n/index'
import type { IncompleteAnalysis } from '../rules/features/audit/types'

afterEach(cleanup)
const diagnostic: IncompleteAnalysis = { engine: 'native', rule_id: 'test-rule', rule_name: 'Test rule', code: 'rule_execution_incomplete', message: 'Budget reached', evidence: { discovery: { truncated: true, reasons: ['max_nodes'], scanned_nodes: 10 } } }

// openDiagnostics renders and opens the localized toolbar entry.
function openDiagnostics(items: IncompleteAnalysis[], locale: 'en-US' | 'zh-CN' = 'en-US') {
  const result = render(<I18nProvider locale={locale}><SecurityDiagnosticsDialog items={items} /></I18nProvider>)
  fireEvent.click(screen.getByRole('button', { name: /diagnostics|扫描诊断/ }))
  return result
}

it('disables the empty diagnostic entry', () => {
  render(<I18nProvider locale="en-US"><SecurityDiagnosticsDialog /></I18nProvider>)
  expect((screen.getByRole('button', { name: 'Scan diagnostics (0)' }) as HTMLButtonElement).disabled).toBe(true)
})

it('deduplicates repeated reports and keeps statistics collapsed', () => {
  openDiagnostics([diagnostic, structuredClone(diagnostic)])
  expect(screen.getByText('1 diagnostic types · 1 affected rules')).toBeTruthy()
  expect(screen.getAllByRole('heading', { name: 'Test rule' })).toHaveLength(1)
  expect(document.querySelector('.security-diagnostic-statistics')?.hasAttribute('open')).toBe(false)
  expect(screen.queryByText('Budget reached')).toBeNull()
  expect(document.querySelector('pre')).toBeNull()
})

it.each(['Escape', 'footer', 'header', 'backdrop'])('closes using %s and restores focus', (method) => {
  openDiagnostics([diagnostic])
  const trigger = screen.getByRole('button', { name: 'Scan diagnostics (1)' })
  if (method === 'Escape') fireEvent.keyDown(document, { key: 'Escape' })
  else if (method === 'backdrop') fireEvent.mouseDown(document.querySelector('.modal-backdrop')!)
  else fireEvent.click(document.querySelector(method === 'footer' ? '.modal-footer button' : '.modal-close')!)
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(document.activeElement).toBe(trigger)
})

it('deduplicates original evidence across carriers while preserving distinct positions', () => {
  const gap = { id: 'carrier1', code: 'value_definition_missing', scope: 'root' as const, from: 'NODE::private', diagnostic: { code: 'value_definition_missing', file_path: 'pkg/a.go', node_id: 'NODE::original', line: 20 } }
  const item: IncompleteAnalysis = { ...diagnostic, evidence: { node: { pair: { gaps: [gap, { ...gap, id: 'carrier2', from: 'NODE::other' }, { ...gap, diagnostic: { ...gap.diagnostic, line: 21 } }] } } } }
  const snapshot = JSON.stringify(item)
  openDiagnostics([item], 'zh-CN')
  expect(document.querySelector('.security-diagnostic-row strong')?.textContent).toBe('缺少可达值定义 ×2')
  expect(screen.getByText('pkg/a.go:20')).toBeTruthy()
  expect(screen.getByText('pkg/a.go:21')).toBeTruthy()
  expect(document.querySelector('.security-diagnostic-row details')?.hasAttribute('open')).toBe(false)
  expect(screen.getByRole('dialog').textContent).not.toContain('NODE::')
  expect(JSON.stringify(item)).toBe(snapshot)
})

it('keeps stages, scopes and normal exclusions separate', () => {
  const gap = { id: 'gap', code: 'callsite_conflict', scope: 'root' as const, nature: 'evidence_missing' }
  const item: IncompleteAnalysis = { ...diagnostic, evidence: { node: { pair: { gaps: [gap, { ...gap, scope: 'pair' }, { ...gap, nature: 'normal_filter' }] }, neighborhood: { gaps: [gap] } } } }
  openDiagnostics([item])
  expect(screen.getByText('4 diagnostic types · 1 affected rules')).toBeTruthy()
  expect(document.querySelectorAll('.security-diagnostic-missing')).toHaveLength(3)
  expect(document.querySelector('details.security-diagnostic-normal')?.hasAttribute('open')).toBe(false)
})

it('localizes unknown diagnostics and hides technical text even after expansion', () => {
  openDiagnostics([{ ...diagnostic, evidence: undefined, code: 'future_code', message: 'raw internal error NODE::secret' }], 'zh-CN')
  expect(screen.getByText('其他分析限制 ×1')).toBeTruthy()
  expect(screen.getByRole('dialog').textContent).not.toMatch(/future_code|raw internal|NODE::|test-rule/)
})

it('shows a generic localized notice for a message-only failure', () => {
  render(<I18nProvider locale="en-US"><SecurityDiagnosticsDialog message="private backend error" /></I18nProvider>)
  fireEvent.click(screen.getByRole('button', { name: 'Scan diagnostics (1)' }))
  expect(screen.getByText('Rule execution incomplete')).toBeTruthy()
  expect(screen.queryByText('private backend error')).toBeNull()
})

it('does not count a budget summary twice when structured evidence exists', () => {
  openDiagnostics([{ ...diagnostic, evidence: { node: { pair: { truncated: true, truncation_reasons: ['max_nodes'], gaps: [{ id: 'budget', code: 'max_nodes', nature: 'budget_truncated' }] } } } }])
  expect(screen.getByText('1 diagnostic types · 1 affected rules')).toBeTruthy()
  expect(document.querySelectorAll('.security-diagnostic-row')).toHaveLength(1)
})

it('handles empty structured evidence and obtains missing names from the rule catalog', () => {
  render(<I18nProvider locale="en-US"><SecurityDiagnosticsDialog items={[{ ...diagnostic, rule_name: undefined, evidence: { node: {} } }]} rules={[{ id: 'test-rule', name: 'Catalog rule' } as never]} /></I18nProvider>)
  fireEvent.click(screen.getByRole('button', { name: 'Scan diagnostics (1)' }))
  expect(screen.getByRole('heading', { name: 'Catalog rule' })).toBeTruthy()
  expect(screen.getByText('Rule execution incomplete ×1')).toBeTruthy()
})

it('updates translations and clears diagnostics when the report changes', () => {
  const { rerender } = openDiagnostics([diagnostic])
  rerender(<I18nProvider locale="zh-CN"><SecurityDiagnosticsDialog items={[diagnostic]} /></I18nProvider>)
  expect(screen.getByRole('button', { name: '扫描诊断 (1)' })).toBeTruthy()
  rerender(<I18nProvider locale="zh-CN"><SecurityDiagnosticsDialog items={[]} /></I18nProvider>)
  expect(screen.queryByRole('dialog')).toBeNull()
})
