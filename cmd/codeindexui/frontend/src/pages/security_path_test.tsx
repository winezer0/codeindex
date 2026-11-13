// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { SecurityPage } from '../rules/pages/security_page'
import { I18nProvider } from '../rules/i18n/index'
import type { Candidate } from '../rules/features/audit/types'

vi.mock('../rules/api', () => ({ loadSecurityRules: vi.fn().mockResolvedValue({ rules: [] }), runSecurityScan: vi.fn() }))
afterEach(cleanup)

it.each([
  { name: 'native confidence without a candidate score', confidence: .9, candidateScore: undefined, expected: '90%' },
  { name: 'path score differs from the candidate score', confidence: .9, candidateScore: .2, expected: '90%' },
  { name: 'missing path score is not invented', confidence: undefined, candidateScore: .8, expected: 'unknown' },
])('keeps the table and expanded path consistent: $name', ({ confidence, candidateScore, expected }) => {
  const candidate: Candidate = {
    id: 'result', status: 'sink_only', type: 'injection.sql', rule_type: 'call', rule_name: 'Exec',
    location: { file_path: 'pkg/conf/conf.go', line_start: 82, line_end: 82 },
    confidence: candidateScore === undefined ? undefined : { label: 'candidate', numeric: candidateScore },
    evidence: [{ role: 'flow', type: 'graph_path', graph_path: { id: 'path', node_ids: ['caller', 'sink'], confidence, state: 'resolved', edges: [] } }],
  }
  render(<I18nProvider locale="en-US"><SecurityPage status={{ ready: true, report: { summary: '', candidates: { candidates: [candidate] } } }} onReport={() => {}} /></I18nProvider>)
  const row = document.querySelector('.security-result-row') as HTMLElement
  const cells = within(row).getAllByRole('cell')
  expect(cells[6].textContent).toBe('pkg/conf/conf.go:82')
  expect(cells[9].textContent).toBe(expected)
  fireEvent.click(row)
  const pathLabel = document.querySelector('.flow-path-label') as HTMLElement
  expect(within(pathLabel).getByText(expected)).toBeTruthy()
  expect(screen.getByText('pkg/conf/conf.go:82')).toBeTruthy()
})
