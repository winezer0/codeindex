import { describe, expect, it } from 'vitest'

import type { Candidate } from '../features/audit/types'
import { countRuleTypes, countSeverities, filterCandidates } from './security_page'

const values: Candidate[] = [
  { id: '1', status: 'candidate', type: 'SQL Injection', rule_type: 'direct', locate: 'CODE', severity: 'critical', cwe: 'CWE-89', location: { file_path: 'db.go', line_start: 4, line_end: 4, symbol: 'query' } },
  { id: '2', status: 'candidate', type: 'XSS', rule_type: 'call', locate: 'NODE', claimed_severity: 'medium', location: { file_path: 'view.ts', line_start: 8, line_end: 8 } },
]

describe('security result helpers', () => {
  it('filters by free text and severity', () => {
    expect(filterCandidates(values, 'sql injection', '')).toEqual([values[0]])
    expect(filterCandidates(values, 'view', 'medium')).toEqual([values[1]])
    expect(filterCandidates(values, '', 'high')).toEqual([])
  })

  it('counts all supported severity levels', () => {
    expect(countSeverities(values)).toEqual({ critical: 1, high: 0, medium: 1, low: 0, info: 0 })
  })

  it('filters and counts results by rule type', () => {
    expect(filterCandidates(values, '', '', ['direct/CODE']).map((item) => item.id)).toEqual(['1'])
    expect(filterCandidates(values, '', '', ['call/NODE']).map((item) => item.id)).toEqual(['2'])
    expect(countRuleTypes(values)).toMatchObject({ 'direct/CODE': 1, 'call/NODE': 1 })
  })
})

it('searches summaries in both native and session finding views', () => {
  const candidates: Candidate[] = [{ id: 'read', type: 'resource', status: 'detected', location: { file_path: 'handler.go', line_start: 2, line_end: 2 },
    evidence: [{ role: 'sink', type: 'observation', summary: 'Unbounded response allocation' }] }]
  expect(filterCandidates(candidates, 'response allocation', '').map((item) => item.id)).toEqual(['read'])
})
