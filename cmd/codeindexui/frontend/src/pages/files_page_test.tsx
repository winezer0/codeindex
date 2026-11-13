// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { loadFiles, loadImportBindings, loadSource } from '../api'
import { I18nProvider } from '../i18n'
import type { FileListResponse } from '../features/graph/types'
import { FilesPage, unknownLanguageFilter } from './files_page'

vi.mock('../api', () => ({ loadFiles: vi.fn(), loadImportBindings: vi.fn(), loadSource: vi.fn() }))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('FilesPage language filter', () => {
  it('reloads data when the graph context changes', async () => {
    vi.mocked(loadFiles).mockResolvedValue({ files: [], total: 0, page: 1, page_size: 25, total_pages: 1, total_size: 0, truncated: false, languages: [] })
    const { rerender } = render(<I18nProvider><FilesPage ready contextKey="project-a" /></I18nProvider>)
    await waitFor(() => expect(loadFiles).toHaveBeenCalledTimes(1))

    rerender(<I18nProvider><FilesPage ready contextKey="project-b" /></I18nProvider>)
    await waitFor(() => expect(loadFiles).toHaveBeenCalledTimes(2))
  })

  it('renders and submits the unknown language option', async () => {
    const response: FileListResponse = {
      files: [{ path: 'README', language: '', workspace_id: 'ws', repo_prefix: 'repo', project_id: 'docs', scope_id: 'docs-scope', node_count: 0, size: 10 }],
      total: 1, page: 1, page_size: 25, total_pages: 1, total_size: 10, truncated: false,
      languages: [unknownLanguageFilter],
    }
    vi.mocked(loadFiles).mockResolvedValue(response)
    vi.mocked(loadImportBindings).mockResolvedValue([])
    vi.mocked(loadSource).mockResolvedValue({ path: '', target_line: 0, start_line: 0, end_line: 0, lines: [] })

    render(<I18nProvider><FilesPage ready /></I18nProvider>)

    const languageFilter = await screen.findByRole('group')
    expect(languageFilter.textContent).toContain('语言')
    await waitFor(() => expect(screen.getByRole('group').textContent).toContain('未知'))
    fireEvent.click(languageFilter)
    expect(screen.getByRole('checkbox', { name: '未知' })).toBeTruthy()

    fireEvent.click(screen.getByRole('checkbox', { name: '未知' }))
    await waitFor(() => expect(loadFiles).toHaveBeenLastCalledWith(null, '', expect.objectContaining({ language: unknownLanguageFilter })))
  })

  it('loads imports for the selected file and opens an import declaration', async () => {
    vi.mocked(loadFiles).mockResolvedValue({
      files: [{ path: 'main.py', language: 'python', workspace_id: 'ws', repo_prefix: 'repo', project_id: 'app', scope_id: 'app-scope', node_count: 1, size: 20 }],
      total: 1, page: 1, page_size: 25, total_pages: 1, total_size: 20, truncated: false, languages: ['python'],
    })
    vi.mocked(loadSource).mockResolvedValue({ path: 'main.py', target_line: 1, start_line: 1, end_line: 4, lines: [{ number: 1, text: 'source', target: true }] })
    vi.mocked(loadImportBindings).mockResolvedValue([{ workspace_id: 'ws', repo_prefix: 'repo', project_id: 'app', scope_id: 'app-scope', file_path: 'main.py', language: 'python', import_site_id: 'site-1', raw_import_path: '', import_path: 'pkg', local_name: 'run', imported_name: 'execute', exported_name: '', declared_package_name: '', unit_hint: { unit_kind: '', module_id: '', logical_path: '', display_name: '' }, target_unit_id: '', candidate_unit_ids: [], binding_kind: 'named', start_line: 3, start_col: 5, binding_ordinal: 0, resolution_source: '', origin: '', module_class: 0, resolution_state: 0 }])

    render(<I18nProvider><FilesPage ready /></I18nProvider>)
    fireEvent.click((await screen.findAllByText('main.py'))[0])

    await waitFor(() => expect(loadImportBindings).toHaveBeenCalledWith('main.py', expect.objectContaining({ project_id: 'app', scope_id: 'app-scope' }), expect.any(AbortSignal)))
    fireEvent.click(await screen.findByRole('button', { name: 'main.py:3:5' }))
    await waitFor(() => expect(loadSource).toHaveBeenLastCalledWith('main.py', 3, 8, expect.any(AbortSignal)))
  })

  it('shows import loading state before an empty result', async () => {
    vi.mocked(loadFiles).mockResolvedValue({
      files: [{ path: 'main.go', language: 'go', workspace_id: 'ws', repo_prefix: 'repo', project_id: 'app', scope_id: 'scope', node_count: 1, size: 10 }],
      total: 1, page: 1, page_size: 25, total_pages: 1, total_size: 10, truncated: false, languages: ['go'],
    })
    vi.mocked(loadSource).mockResolvedValue({ path: 'main.go', target_line: 1, start_line: 1, end_line: 1, lines: [] })
    let resolveImports!: (value: []) => void
    vi.mocked(loadImportBindings).mockImplementation(() => new Promise((resolve) => { resolveImports = resolve }))
    render(<I18nProvider><FilesPage ready /></I18nProvider>)
    fireEvent.click((await screen.findAllByText('main.go'))[0])
    expect(await screen.findByText('正在加载导入信息')).toBeTruthy()
    expect(screen.queryByText('该文件没有导入信息')).toBeNull()
    resolveImports([])
    expect(await screen.findByText('该文件没有导入信息')).toBeTruthy()
  })
})
