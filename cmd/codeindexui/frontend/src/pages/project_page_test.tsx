// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { ProjectPage } from './project_page'

const defaultSemanticConfig = { enable_lsp: false, enable_scip: false, enable_ts_types: true, enable_go_analysis: true, enable_stdlib_callable_fallback: true }

afterEach(() => { cleanup(); vi.unstubAllGlobals() })

describe('ProjectPage indexing actions', () => {
  it('renders the three index actions in order', () => {
    const onLoad = vi.fn()
    const confirm = vi.fn(() => true)
    vi.stubGlobal('confirm', confirm)
    const onSemanticChange = vi.fn()
    render(<ProjectPage root="C:/repo" projects={[]} status={{ ready: false }} error="" busy={false} includeTestFiles={false} semanticConfig={defaultSemanticConfig}
      onRootChange={() => undefined} onIncludeTestFilesChange={() => undefined} onSemanticConfigChange={onSemanticChange} onLoad={onLoad}
      onSelect={() => undefined} onRefresh={vi.fn()} onClose={() => undefined} onRemove={() => undefined} onCancel={() => undefined} />)

    const load = screen.getByRole('button', { name: 'Load existing index' })
    const start = screen.getByRole('button', { name: 'Auto build index' })
    const rebuild = screen.getByRole('button', { name: 'Force rebuild index' })
    expect(load.compareDocumentPosition(start) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(start.compareDocumentPosition(rebuild) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    fireEvent.click(load)
    fireEvent.click(start)
    fireEvent.click(rebuild)
    expect((screen.getByRole('checkbox', { name: 'Enable LSP' }) as HTMLInputElement).checked).toBe(false)
    expect((screen.getByRole('checkbox', { name: 'Enable SCIP' }) as HTMLInputElement).checked).toBe(false)
		expect((screen.getByRole('checkbox', { name: 'Enable Go Analysis' }) as HTMLInputElement).checked).toBe(true)
		expect((screen.getByRole('checkbox', { name: 'Enable LangTypes' }) as HTMLInputElement).checked).toBe(true)
		const goAnalysis = screen.getByRole('checkbox', { name: 'Enable Go Analysis' })
		const langTypes = screen.getByRole('checkbox', { name: 'Enable LangTypes' })
		const stdlibFallback = screen.getByRole('checkbox', { name: 'Enable standard-library callable fallback' })
		expect(goAnalysis.compareDocumentPosition(langTypes) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
		expect(langTypes.compareDocumentPosition(stdlibFallback) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    fireEvent.click(screen.getByRole('checkbox', { name: 'Enable LSP' }))
    expect(onSemanticChange).toHaveBeenCalledWith({ ...defaultSemanticConfig, enable_lsp: true })
    expect(confirm).toHaveBeenCalledWith('Historical index files will be removed before a full rebuild. Continue?')
    expect(onLoad.mock.calls).toEqual([['load'], ['auto'], ['rebuild']])
  })

  it('renders task phase progress and ETA', () => {
    render(<ProjectPage root="C:/repo" projects={[]} status={{ ready: false }} task={{
      id: 'task-1', state: 'running', stage: 'indexing', root: 'C:/repo', action: 'rebuild', include_test_files: false, semantic_config: defaultSemanticConfig,
      started_at: new Date(Date.now() - 60000).toISOString(), progress: {
        phase: 'phase1_parse', operation: 'parse_source_files', execution: 1, state: 'running', completed: 25, total: 100, unit: 'files', percent: 25, elapsed_ms: 60000, operation_elapsed_ms: 10000, eta_ms: 45000,
      },
    }} error="" busy={false} includeTestFiles={false} semanticConfig={defaultSemanticConfig}
      onRootChange={() => undefined} onIncludeTestFilesChange={() => undefined} onSemanticConfigChange={() => undefined} onLoad={() => undefined}
      onSelect={() => undefined} onRefresh={vi.fn()} onClose={() => undefined} onRemove={() => undefined} onCancel={() => undefined} />)

    expect(screen.getByText('Parsing code')).toBeTruthy()
    expect(screen.getByText('Current operation 25 / 100 files')).toBeTruthy()
    expect(screen.getAllByText(/Parsing source files/).length).toBeGreaterThan(0)
    expect(screen.getByText('25%')).toBeTruthy()
    expect(screen.getByText(/Estimated 45s remaining/)).toBeTruthy()
    expect(screen.getByRole('progressbar').getAttribute('aria-valuenow')).toBe('25')
  })

  it('does not invent a percentage when an operation has no known total', () => {
    render(<ProjectPage root="C:/repo" projects={[]} status={{ ready: false }} task={{
      id: 'task-2', state: 'running', stage: 'indexing', root: 'C:/repo', action: 'auto', include_test_files: false, semantic_config: defaultSemanticConfig,
      started_at: new Date(Date.now() - 60000).toISOString(), progress: {
        phase: 'phase3_resolver', operation: 'resolve_cross_repo', execution: 2, state: 'running', completed: 4, total: 0, unit: 'facts', elapsed_ms: 60000, operation_elapsed_ms: 60000,
      },
    }} error="" busy={false} includeTestFiles={false} semanticConfig={defaultSemanticConfig}
      onRootChange={() => undefined} onIncludeTestFilesChange={() => undefined} onSemanticConfigChange={() => undefined} onLoad={() => undefined}
      onSelect={() => undefined} onRefresh={vi.fn()} onClose={() => undefined} onRemove={() => undefined} onCancel={() => undefined} />)

    expect(screen.getByText('Current operation 4 facts; total unknown')).toBeTruthy()
    expect(screen.getByText(/Resolving cross-repository relationships \(run 2\) - running/)).toBeTruthy()
    expect(screen.getByRole('progressbar').getAttribute('aria-valuenow')).toBeNull()
  })

  it('shows cancellation confirmation, hides stale ETA, and blocks new actions', () => {
    render(<ProjectPage root="C:/repo" projects={[]} status={{ ready: false }} task={{
      id: 'task-1', state: 'cancelling', stage: 'indexing', root: 'C:/repo', action: 'rebuild', include_test_files: false, semantic_config: defaultSemanticConfig,
      started_at: new Date(Date.now() - 60000).toISOString(), cancel_requested_at: new Date(Date.now() - 31000).toISOString(), cancel_slow: true,
      progress: { phase: 'phase1_parse', completed: 25, total: 100, unit: 'files', percent: 42, elapsed_ms: 60000, eta_ms: 45000 },
    }} error="" busy={false} includeTestFiles={false} semanticConfig={defaultSemanticConfig}
      onRootChange={() => undefined} onIncludeTestFilesChange={() => undefined} onSemanticConfigChange={() => undefined} onLoad={() => undefined}
      onSelect={() => undefined} onRefresh={vi.fn()} onClose={() => undefined} onRemove={() => undefined} onCancel={() => undefined} />)

    expect(screen.getByText(/Cancellation requested/)).toBeTruthy()
    expect(screen.getByText(/Cancellation is taking longer/)).toBeTruthy()
    expect(screen.getByText('Waiting for the indexer to exit…')).toBeTruthy()
    expect(screen.queryByText(/Estimated 45s remaining/)).toBeNull()
    expect(screen.queryByRole('button', { name: 'Cancel' })).toBeNull()
    expect((screen.getByRole('button', { name: 'Auto build index' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('shows a final cancellation result after the task exits', () => {
    render(<ProjectPage root="C:/repo" projects={[]} status={{ ready: false }} task={{
      id: 'task-1', state: 'cancelled', stage: 'indexing', root: 'C:/repo', action: 'rebuild', include_test_files: false, semantic_config: defaultSemanticConfig,
      started_at: new Date(Date.now() - 60000).toISOString(), finished_at: new Date(Date.now() - 1000).toISOString(), cancel_elapsed_ms: 12000,
    }} error="" busy={false} includeTestFiles={false} semanticConfig={defaultSemanticConfig}
      onRootChange={() => undefined} onIncludeTestFilesChange={() => undefined} onSemanticConfigChange={() => undefined} onLoad={() => undefined}
      onSelect={() => undefined} onRefresh={vi.fn()} onClose={() => undefined} onRemove={() => undefined} onCancel={() => undefined} />)

    expect(screen.getByText(/Cancelled/)).toBeTruthy()
    expect(screen.getByText('Index cancelled after 12s')).toBeTruthy()
    expect((screen.getByRole('button', { name: 'Auto build index' }) as HTMLButtonElement).disabled).toBe(false)
  })

  it('shows close only for the active recent project', () => {
    const onClose = vi.fn()
    render(<ProjectPage root="C:/active" projects={[{ id: 'active', name: 'active', root: 'C:/active' }, { id: 'other', name: 'other', root: 'C:/other' }]} status={{ ready: true, root: 'C:/active' }} error="" busy={false} includeTestFiles={false} semanticConfig={defaultSemanticConfig}
      onRootChange={() => undefined} onIncludeTestFilesChange={() => undefined} onSemanticConfigChange={() => undefined} onLoad={() => undefined}
      onSelect={() => undefined} onRefresh={vi.fn()} onClose={onClose} onRemove={() => undefined} onCancel={() => undefined} />)

    const close = screen.getByRole('button', { name: 'Close connection' })
    fireEvent.click(close)
    expect(onClose).toHaveBeenCalledTimes(1)
    expect(screen.getAllByRole('button', { name: 'Close connection' })).toHaveLength(1)
  })
})
