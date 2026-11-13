// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { loadProjectImportBindings } from '../api'
import { I18nProvider } from '../i18n'
import type { ImportBindingResponse } from '../import_types'
import { ImportsPage } from './imports_page'

vi.mock('../api', () => ({ loadProjectImportBindings: vi.fn() }))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

const response: ImportBindingResponse = {
  files: [{ identity: 'main', workspace_id: 'ws', repo_prefix: 'repo', project_id: 'app', scope_id: 'scope', file_path: 'src/main.go', binding_count: 1, units: [{ identity: 'net-http', hint_unit_kind: 'package', hint_module_id: 'std', hint_logical_path: 'net/http', hint_display_name: 'http', target_unit_id: '', candidate_unit_ids: [], resolution_state: 2, binding_count: 1, bindings: [{
    workspace_id: 'ws', repo_prefix: 'repo', project_id: 'app', scope_id: 'scope', file_path: 'src/main.go', language: 'go', import_site_id: 'go_packages:src/main.go:3:2', raw_import_path: '', import_path: 'net/http', local_name: 'http', imported_name: 'Client', exported_name: '', declared_package_name: 'http', unit_hint: { unit_kind: 'package', module_id: 'std', logical_path: 'net/http', display_name: 'http' }, target_unit_id: '', candidate_unit_ids: [], binding_kind: 'named', start_line: 3, start_col: 2, binding_ordinal: 0, resolution_source: 'go_packages', origin: 'ast_resolved', module_class: 3, resolution_state: 2,
  }] }] }], total_files: 1, total_bindings: 1, page: 1, page_size: 25, total_pages: 1,
}

describe('ImportsPage', () => {
  it('uses the shared unknown module-class display in binding details', async () => {
    vi.mocked(loadProjectImportBindings).mockResolvedValue({
      ...response,
      files: [{ ...response.files[0], units: [{ ...response.files[0].units[0], bindings: [{ ...response.files[0].units[0].bindings[0], module_class: 0 }] }] }],
    })
    render(<I18nProvider><ImportsPage ready /></I18nProvider>)
    await waitFor(() => expect(screen.getByText('net/http')).toBeTruthy())
    fireEvent.click(screen.getByText('net/http'))
    expect(screen.getByText('未知').textContent).toBe('未知')
  })

  it('renders all import binding fields and selected details', async () => {
    vi.mocked(loadProjectImportBindings).mockResolvedValue(response)
    render(<I18nProvider><ImportsPage ready /></I18nProvider>)

    await waitFor(() => expect(screen.getAllByText('net/http')).toHaveLength(1))
    expect(screen.getByText('已解析').classList.contains('resolution-resolved')).toBe(true)
    expect(screen.getAllByText('src/main.go')).toHaveLength(1)
    expect(screen.queryByText('Client')).toBeNull()
    fireEvent.click(screen.getByText('net/http'))
    expect(screen.getByText('Client')).toBeTruthy()
    expect(screen.getAllByText('空值').length).toBeGreaterThan(0)
    expect(screen.getByText('标准库')).toBeTruthy()
    expect(screen.getAllByText('ast_resolved').length).toBeGreaterThan(0)
    expect(screen.getAllByText('go_packages').length).toBeGreaterThan(0)
  })

  it('renders an unspecified resolution state as localized text', async () => {
    vi.mocked(loadProjectImportBindings).mockResolvedValue({
      ...response,
      files: [{ ...response.files[0], units: [{ ...response.files[0].units[0], bindings: [{ ...response.files[0].units[0].bindings[0], resolution_state: 0 }] }] }],
    })
    render(<I18nProvider><ImportsPage ready /></I18nProvider>)
    await waitFor(() => expect(screen.getByText('未指定').classList.contains('resolution-unspecified')).toBe(true))
  })

  it('renders grouped bindings once in the compact table', async () => {
    vi.mocked(loadProjectImportBindings).mockResolvedValue({
      ...response,
      files: [{ ...response.files[0], binding_count: 3, units: [
        { ...response.files[0].units[0], identity: 'unit-a', hint_display_name: '', hint_logical_path: '', hint_module_id: '', target_unit_id: 'unit-a', binding_count: 2, bindings: [{ ...response.files[0].units[0].bindings[0], local_name: 'first', target_unit_id: 'unit-a', start_line: 1 }, { ...response.files[0].units[0].bindings[0], local_name: 'last', target_unit_id: 'unit-a', start_line: 3 }] },
        { ...response.files[0].units[0], identity: 'unit-b', hint_display_name: '', hint_logical_path: '', hint_module_id: '', target_unit_id: 'unit-b', binding_count: 1, bindings: [{ ...response.files[0].units[0].bindings[0], local_name: 'middle', target_unit_id: 'unit-b', start_line: 2 }] },
      ] }],
      total_bindings: 3,
    })
    const { container } = render(<I18nProvider><ImportsPage ready /></I18nProvider>)
    await waitFor(() => expect(screen.getByText('first')).toBeTruthy())
    expect(screen.getByText('middle')).toBeTruthy()
    expect(screen.getByText('last')).toBeTruthy()
    expect(container.querySelectorAll('tbody tr')).toHaveLength(3)
  })

  it('clears stale project data when the next request fails', async () => {
    vi.mocked(loadProjectImportBindings).mockResolvedValueOnce(response).mockRejectedValueOnce(new Error('load failed'))
    const { rerender } = render(<I18nProvider><ImportsPage ready contextKey="first" /></I18nProvider>)
    await waitFor(() => expect(screen.getAllByText('net/http')).toHaveLength(1))
    rerender(<I18nProvider><ImportsPage ready contextKey="second" /></I18nProvider>)
    await waitFor(() => expect(screen.getByText('load failed')).toBeTruthy())
    expect(screen.queryByText('Client')).toBeNull()
  })

  it('returns to the first page when the current page becomes invalid', async () => {
    vi.mocked(loadProjectImportBindings)
      .mockResolvedValueOnce({ ...response, total_files: 3, total_pages: 3 })
      .mockResolvedValueOnce({ ...response, files: [], page: 3, total_files: 0, total_bindings: 0, total_pages: 1 })
      .mockResolvedValueOnce(response)
    const { container } = render(<I18nProvider><ImportsPage ready /></I18nProvider>)
    await waitFor(() => expect(container.querySelector('.page-number')?.textContent).toContain('1 / 3'))
    const buttons = container.querySelectorAll<HTMLButtonElement>('.pagination button')
    fireEvent.click(buttons[buttons.length - 1])
    await waitFor(() => expect(vi.mocked(loadProjectImportBindings).mock.calls.at(-1)?.[2]?.page).toBe(1))
    await waitFor(() => expect(screen.getAllByText('net/http')).toHaveLength(1))
  })
})
