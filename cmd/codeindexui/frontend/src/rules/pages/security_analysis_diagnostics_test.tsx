// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import { GRAPH_QUERY_INCOMPLETE, RULE_EXECUTION_INCOMPLETE } from '../features/audit/types'
import { SecurityAnalysisDiagnostics } from './security_analysis_diagnostics'

afterEach(cleanup)

describe('SecurityAnalysisDiagnostics', () => {
  it('keeps zero-finding query gaps visible with pair and upgrade states', () => {
    render(<SecurityAnalysisDiagnostics items={[{
      engine: 'rule', rule_id: 'rule-id', rule_name: 'boundary', code: GRAPH_QUERY_INCOMPLETE, revision: 'frozen',
      evidence: { evidence: { gaps: [{ id: 'gap', code: 'value_definition_missing' }], truncation: { truncated: true, reasons: ['state_budget'] }, upgrade_statuses: [{ candidate_key: 'candidate', state: 'unsupported_mechanism' }] }, pairs: [{ source_id: 'source', target_id: 'sink', state: 'incomplete' }] },
    }]} />)
    expect(screen.getByText('Some queries are incomplete. Zero findings do not establish that the scanned code is safe.')).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'boundary' })).toBeTruthy()
    expect(screen.getByText('search-state budget exhausted ×1')).toBeTruthy()
    expect(screen.getByText('Reaching value definition unavailable ×1')).toBeTruthy()
    expect(screen.getByText('Incomplete ×1')).toBeTruthy()
    expect(screen.getByText('Other analysis limitations ×1')).toBeTruthy()
    expect(screen.getByText('4 diagnostic types')).toBeTruthy()
    expect(screen.queryByText('frozen')).toBeNull()
  })

  it('renders native NODE and CODE flow gaps together with discovery truncation', () => {
    render(<SecurityAnalysisDiagnostics items={[{
      engine: 'rule', rule_name: 'native', code: RULE_EXECUTION_INCOMPLETE,
      evidence: {
        discovery: { truncated: true, reasons: ['max_nodes', 'max_candidates'], scanned_nodes: 256, scanned_edges: 363 },
        node: { pair: { pairs: [{ source_id: 's', target_id: 't', state: 'incomplete' }], gaps: [{ id: 'missing', code: 'value_definition_missing' }] } },
        code: { flows: [{ neighborhood: { gaps: [{ id: 'opaque', code: 'opaque_value_flow' }] } }] },
      },
    }]} />)
    expect(screen.getByText('Node discovery · Value-flow discovery: 256 nodes, 363 edges inspected')).toBeTruthy()
    expect(document.querySelector('.security-diagnostic-statistics')?.hasAttribute('open')).toBe(false)
    expect(screen.getByText('node budget exhausted ×1')).toBeTruthy()
    expect(screen.getByText('candidate budget exhausted ×1')).toBeTruthy()
    expect(screen.getByText('Reaching value definition unavailable ×1')).toBeTruthy()
    expect(screen.getByText('Opaque value flow ×1')).toBeTruthy()
    expect(screen.getByText('Incomplete ×1')).toBeTruthy()
    expect(document.querySelector('pre')).toBeNull()
  })

  it('renders unknown diagnostics and absent evidence without claiming completeness', () => {
    const { rerender, container } = render(<SecurityAnalysisDiagnostics />)
    expect(container.innerHTML).toBe('')
    rerender(<SecurityAnalysisDiagnostics items={[{ engine: 'scanner', code: 'unknown' }, { engine: 'rule', rule_id: 'only-id', code: GRAPH_QUERY_INCOMPLETE, evidence: { evidence: { gaps: null, degraded_reasons: null, upgrade_statuses: null }, pairs: null } }]} />)
    expect(screen.getByRole('heading', { name: 'Rule analysis' })).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'only-id' })).toBeTruthy()
    expect(screen.getByText('Other analysis limitations ×1')).toBeTruthy()
    expect(screen.getByText('Query incomplete ×1')).toBeTruthy()
  })
})
