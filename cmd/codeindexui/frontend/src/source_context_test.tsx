// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { loadSource } from './api'
import { FlowDiagnostics } from './flow_path_results'
import { SourceContext } from './source_context'
import type { FlowGapEvidence } from './features/flow/types'
import type { SourceResponse } from './features/graph/types'

vi.mock('./api', () => ({ loadSource: vi.fn() }))

const excerpt: SourceResponse = {
  path: 'exec.go', target_line: 26, start_line: 25, end_line: 27,
  lines: [
    { number: 25, text: '// response', target: false },
    { number: 26, text: 'c.Writer.Write(commandResults)', target: true },
    { number: 27, text: 'return', target: false },
  ],
}

beforeEach(() => { vi.mocked(loadSource).mockResolvedValue(excerpt) })
afterEach(() => { cleanup(); vi.resetAllMocks() })

// openEvidence expands only the source-context disclosure under a diagnostic record.
function openEvidence() {
  const evidence = screen.getByText('Source context').closest('details')!
  evidence.open = true
  fireEvent(evidence, new Event('toggle'))
  return evidence
}

// showDiagnostic opens the existing warning dialog without loading source eagerly.
function showDiagnostic(gap: FlowGapEvidence) {
  render(<FlowDiagnostics queries={[{ profile: 'taint', truncation: { truncated: false }, coverage_limited: true, gap_evidence: [gap] }]} />)
  fireEvent.click(screen.getByRole('button', { name: /Warnings and diagnostics/ }))
}

describe('diagnostic source evidence', () => {
  it('keeps source and JSON as sibling disclosures and loads source only when expanded', async () => {
    showDiagnostic({ id: 'access', code: 'access_value_flow_unproven', boundary_edge: { from: 'field', to: 'handler', kind: 'reads', file_path: 'exec.go', line: 26 } })
    expect(loadSource).not.toHaveBeenCalled()
    expect(screen.queryByText('Original evidence')).toBeNull()
    const source = screen.getByText('Source context').closest('details')!
    const metadata = screen.getByText('Diagnostic data (JSON)').closest('details')!
    expect(source.parentElement).toBe(metadata.parentElement)
    expect(source.open).toBe(false)
    expect(metadata.open).toBe(false)
    metadata.open = true
    fireEvent(metadata, new Event('toggle'))
    expect(source.open).toBe(false)
    expect(loadSource).not.toHaveBeenCalled()
    const evidence = openEvidence()
    await screen.findByText('c.Writer.Write(commandResults)', { exact: false })
    expect(loadSource).toHaveBeenCalledExactlyOnceWith('exec.go', 26, 6, expect.any(AbortSignal))
    expect(evidence.querySelector('.source-line.target')?.textContent).toBe('   26 c.Writer.Write(commandResults)\n')
    expect(metadata.open).toBe(true)
    expect(screen.getAllByText('Source context')).toHaveLength(1)
    expect(metadata.querySelector('pre')?.textContent).toContain('"id": "access"')
    source.open = false
    fireEvent(source, new Event('toggle'))
    expect(metadata.open).toBe(true)
    expect(evidence.querySelector('.source-lines')).toBeNull()
  })

  it('uses a diagnostic location when its boundary edge has no usable position', async () => {
    showDiagnostic({ id: 'missing', code: 'value_definition_missing', boundary_edge: { from: 'field', to: 'handler', kind: 'reads', file_path: 'exec.go', line: 0 }, diagnostic: { code: 'value_definition_missing', file_path: 'binding.go', line: 17 } })
    expect(screen.getByText('Reaching value definition unavailable · binding.go:17')).toBeTruthy()
    openEvidence()
    await waitFor(() => expect(loadSource).toHaveBeenCalledExactlyOnceWith('binding.go', 17, 6, expect.any(AbortSignal)))
  })

  it('keeps JSON accessible without guessing a source position', () => {
    showDiagnostic({ id: 'unlocated', code: 'callsite_missing' })
    openEvidence()
    expect(screen.getByText('This diagnostic has no source location. Expand diagnostic data for details.')).toBeTruthy()
    expect(loadSource).not.toHaveBeenCalled()
    expect(screen.getByText('Diagnostic data (JSON)').closest('details')?.querySelector('pre')?.textContent).toContain('"id": "unlocated"')
  })

  it('retains diagnostic data when source reading fails', async () => {
    vi.mocked(loadSource).mockRejectedValueOnce(new Error('file missing'))
    showDiagnostic({ id: 'gone', code: 'callsite_missing', diagnostic: { code: 'callsite_missing', file_path: 'deleted.go', line: 8 } })
    openEvidence()
    expect(await screen.findByText('Source unavailable: file missing')).toBeTruthy()
    expect(screen.getByText('Diagnostic data (JSON)')).toBeTruthy()
  })
})

describe('shared source context', () => {
  it.each([
    { file: undefined, line: 26 },
    { file: 'exec.go', line: 0 },
    { file: 'exec.go', line: -1 },
  ])('does not load an invalid location: %j', (location) => {
    const { container } = render(<SourceContext {...location} />)
    expect(container.textContent).toBe('')
    expect(loadSource).not.toHaveBeenCalled()
  })

  it('does not let an older response replace the current location', async () => {
    let finishOld!: (value: SourceResponse) => void
    vi.mocked(loadSource).mockImplementationOnce(() => new Promise((resolve) => { finishOld = resolve }))
    const { rerender, unmount } = render(<SourceContext file="old.go" line={1} />)
    const oldSignal = vi.mocked(loadSource).mock.calls[0][3]!
    rerender(<SourceContext file="exec.go" line={26} />)
    await screen.findByText('c.Writer.Write(commandResults)', { exact: false })
    expect(oldSignal.aborted).toBe(true)
    finishOld({ ...excerpt, lines: [{ number: 1, text: 'obsolete()', target: true }] })
    await waitFor(() => expect(screen.queryByText('obsolete()', { exact: false })).toBeNull())
    expect(screen.getByText('c.Writer.Write(commandResults)', { exact: false })).toBeTruthy()
    const currentSignal = vi.mocked(loadSource).mock.calls[1][3]!
    unmount()
    expect(currentSignal.aborted).toBe(true)
  })

  it('shows an unavailable message for an empty excerpt', async () => {
    vi.mocked(loadSource).mockResolvedValueOnce({ ...excerpt, lines: [] })
    render(<SourceContext file="exec.go" line={26} />)
    expect(await screen.findByText('Source unavailable')).toBeTruthy()
  })
})
