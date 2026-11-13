// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { EdgeDetail, GraphDetailsPanel } from './graph_details'

afterEach(cleanup)

describe('GraphDetailsPanel', () => {
  it('renders complete node metadata without requiring a symbol lookup for projections', () => {
    const { container } = render(<GraphDetailsPanel node={{
      id: 'node-1', name: 'run', qual_name: 'pkg.run', kind: 'function', file_path: 'main.go', start_line: 4, end_line: 8,
      start_col: 2, end_col: 18, language: 'go', workspace_id: 'ws', repo_prefix: 'repo', project_id: '.', scope_id: 'scope',
      package: 'pkg', unit_id: 'unit-1', unit_kind: 'package', signature: 'func run()', module_class: 1, resolution_state: 2, declaration_origin: 0, call_boundary_kind: 0,
      type_name: 'Runner', ecosys: 'go', visibility: 'public', external: false, view_only: true, source_code: 'func run() {}',
      doc: 'run documentation', node_meta: { synthetic: false }, access_scope_state: 'complete', access_scopes: [{ scope: 'package' }],
      arg_count: '1..2', contract_id: 'contract-1', contract_meta: { framework: 'http' },
    }} />)

    expect(screen.getAllByText('pkg.run').length).toBeGreaterThan(0)
    expect(screen.getByText('func run()')).toBeTruthy()
    expect(container.querySelector('.code-field .source-code-frame code')?.textContent).toBe('func run()')
    expect(screen.getByText('Local project').className).toBe('badge info')
    expect(screen.getByText('Resolved').className).toBe('badge resolution-resolved')
    expect(screen.getByText('Source', { selector: '.badge' }).className).toBe('badge relation')
    expect(screen.getByText('Complete')).toBeTruthy()
    expect(screen.getByText('ws')).toBeTruthy()
    expect(screen.getByText('unit-1')).toBeTruthy()
    expect(screen.getByText('run documentation')).toBeTruthy()
    expect(screen.getByText('1..2')).toBeTruthy()
    expect(screen.getByText('contract-1')).toBeTruthy()
    expect(screen.getByText('func run() {}')).toBeTruthy()
    const metadata = Array.from(container.querySelectorAll('.json-field .source-code-frame code')).find((item) => item.textContent?.includes('framework'))
    expect(metadata?.textContent).toBe(JSON.stringify({ framework: 'http' }, null, 2))
    expect(metadata?.textContent).toContain('\n  "framework": "http"\n')
    const helpButton = screen.getByRole('button', { name: /Unique identifier of the node/ })
    fireEvent.click(helpButton)
    expect(document.getElementById(helpButton.getAttribute('aria-describedby') || '')?.textContent).toContain('Unique identifier of the node')
    const basicSection = screen.getByText('Basic information').closest('details')
    expect(basicSection?.open).toBe(true)
    fireEvent.click(screen.getByText('Basic information'))
    expect(basicSection?.open).toBe(false)
    expect(screen.getByText('Node markers')).toBeTruthy()
    expect(screen.getByText('Node callers (0)')).toBeTruthy()
    expect(screen.getByText('Node callees (0)')).toBeTruthy()
    expect(screen.getByText('Data-flow relations (0)')).toBeTruthy()
    const metadataSection = screen.getByText('Node markers').closest('details')
    expect(metadataSection?.querySelector('.json-field')).toBeTruthy()
    const sourceSection = screen.getByText(/Source information/).closest('details')
    expect(Array.from(sourceSection?.querySelectorAll('pre') || []).some((item) => item.textContent?.includes('func run() {}'))).toBe(true)
    const sectionTitles = Array.from(container.querySelectorAll('details > summary')).map((item) => item.textContent)
    expect(sectionTitles[sectionTitles.length - 1]).toMatch(/Source information/)
  })

  it('distinguishes empty detail values from explicit unknown values', () => {
    render(<GraphDetailsPanel node={{
      id: 'node-empty', name: 'empty', kind: 'function', file_path: '', start_line: 0,
      language: 'unknown', signature: '',
    }} />)

    expect(screen.getAllByText('Empty').length).toBeGreaterThan(0)
    expect(screen.getAllByText('Unknown')).toHaveLength(2)
  })

  it('renders canonical type evidence and diagnostics in the node detail', () => {
    const node = { id: 'value', name: 'service', kind: 'local', file_path: 'main.py', start_line: 2, language: 'python' }
    render(<GraphDetailsPanel node={node} detail={{ node, callers: [], callees: [], code: '', type_evidence: [{
      role: 'value', result: {
        candidates: [{ target: { id: 'type', name: 'Service', node_kind: 'type' }, evidence: { level: 'inferred', source: 'constructor_dataflow' }, classification: { state: 'resolved' } }],
        effective: [{ target: { id: 'type', name: 'Service' }, evidence: { level: 'inferred', source: 'constructor_dataflow' }, classification: { state: 'resolved' } }],
        conflicts: [{ canonical_keys: ['Service', 'Other'] }], capacity: [{ original_count: 9, retained_count: 8, overflowed: true }], used_fallback: false,
      },
    }] }} />)
    expect(screen.getByText('Type evidence')).toBeTruthy()
    expect(screen.getAllByText('Service').length).toBeGreaterThan(0)
    expect(screen.getByText(/Conflicting types: Service, Other/)).toBeTruthy()
    expect(screen.getByText(/Candidate limit exceeded: 9 → 8/)).toBeTruthy()
  })

  it('renders target-free type facts when no candidate exists', () => {
    const node = { id: 'value', name: 'value', kind: 'local', file_path: 'main.ts', start_line: 2, language: 'typescript' }
    render(<GraphDetailsPanel node={node} detail={{ node, callers: [], callees: [], code: '', type_evidence: [{
      role: 'value', result: {
        candidates: [], effective: [], slots: [{ role: 'value', raw: 'A | B', annotation: 'composite', shape: 'union', evidence: { level: 'declared', source: 'ast_annotation' }, reason: 'composite_type' }], used_fallback: false,
      },
    }] }} />)
    expect(screen.getByText('Type facts')).toBeTruthy()
    expect(screen.getByText('A | B')).toBeTruthy()
    expect(screen.getByText('composite_type')).toBeTruthy()
  })

  it('renders target classification and evidence for an edge', () => {
    render(<EdgeDetail edge={{
      from: 'a', to: 'b', kind: 'calls', target_module_class: 2, target_resolution_state: 3,
      target_relation: 4, resolution_evidence: 16, call_boundary_kind: 1, traversal_direction: 'reverse',
    }} />)

    expect(screen.getByText('2 (Workspace)')).toBeTruthy()
    expect(screen.getByText('Classification and resolution')).toBeTruthy()
    expect(screen.getByText('reverse')).toBeTruthy()
    expect(screen.getByText('16 (module_binding)')).toBeTruthy()
    expect(screen.getByText('Source information (Unavailable)')).toBeTruthy()
    const sectionTitles = Array.from(document.querySelectorAll('.edge-detail details > summary')).map((item) => item.textContent)
    expect(sectionTitles[sectionTitles.length - 1]).toMatch(/Source information/)
  })

  it('renders import semantics and opens the declaration location', () => {
    const onImportSelect = vi.fn()
    const binding = {
      workspace_id: 'ws', repo_prefix: 'repo', project_id: 'app', scope_id: 'scope',
      file_path: 'src/main.py', language: 'python', import_site_id: 'site-1', raw_import_path: '', import_path: 'pkg.service', local_name: 'run', imported_name: 'execute', exported_name: '',
      declared_package_name: 'service', unit_hint: { unit_kind: '', module_id: '', logical_path: '', display_name: '' }, target_unit_id: '', candidate_unit_ids: [], binding_kind: 'named', start_line: 3, start_col: 7, binding_ordinal: 0,
      resolution_source: 'parser_heuristic', origin: 'ast_resolved', module_class: 5, resolution_state: 5,
    }
    render(<GraphDetailsPanel file="src/main.py" imports={[binding]} onImportSelect={onImportSelect} />)

    expect(screen.getByText('run ← execute')).toBeTruthy()
    expect(screen.getByText(/pkg\.service/)).toBeTruthy()
    expect(screen.getByText(/python · named · 5 \(Third-party dependency\) · 5 \(External\)/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'src/main.py:3:7' }))
    expect(onImportSelect).toHaveBeenCalledWith(binding)
  })
})
