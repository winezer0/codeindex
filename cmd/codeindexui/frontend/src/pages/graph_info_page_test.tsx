// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { loadGraphFilterCatalog, loadNodes, loadUNRS } from '../api'
import { I18nProvider, messages } from '../i18n'
import type { GraphInfoResponse, GraphNode } from '../features/graph/types'
import { GraphInfoPage } from './graph_info_page'

vi.mock('../api', () => ({ loadGraphFilterCatalog: vi.fn(), loadNodes: vi.fn(), loadUNRS: vi.fn(), loadEdges: vi.fn() }))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

vi.mocked(loadGraphFilterCatalog).mockResolvedValue({ node_kinds: ['function'], edge_kinds: ['calls'], callable_node_kinds: ['function'] })

const node: GraphNode = {
  id: 'node-1', name: 'run', qual_name: 'pkg.run', kind: 'function', file_path: 'main.go', start_line: 4, end_line: 8, language: 'go', package: 'pkg',
  module_class: 3, resolution_state: 2, declaration_origin: 3,
}
const response: GraphInfoResponse<GraphNode> = { items: [node], total: 1, page: 1, page_size: 25, total_pages: 1, kinds: ['function'] }

describe('GraphInfoPage node classification columns', () => {
  it('shows classification columns for persisted nodes', async () => {
    vi.mocked(loadNodes).mockResolvedValue(response)
    render(<I18nProvider><GraphInfoPage mode="nodes" ready packageFilter="" /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('pkg.run')).toBeTruthy())
    const headers = Array.from(document.querySelectorAll('thead th')).map((header) => header.textContent)
    expect(headers).toContain(messages['zh-CN'].moduleClass)
    expect(headers).toContain(messages['zh-CN'].resolutionState)
    expect(headers).toContain(messages['zh-CN'].declarationOrigin)
    const badgeTexts = Array.from(document.querySelectorAll('tbody td .badge')).map((badge) => badge.textContent || '')
    expect(badgeTexts).toContain(messages['zh-CN'].moduleClassStandardLibrary)
    expect(badgeTexts).toContain(messages['zh-CN'].stateResolved)
    expect(badgeTexts).toContain(messages['zh-CN'].declarationOriginSynthetic)
  })

  it('shows the same classification columns for UNRS nodes', async () => {
    vi.mocked(loadNodes).mockResolvedValue(response)
    vi.mocked(loadUNRS).mockResolvedValue({ ...response, items: [{ ...node, id: 'UNRS::pkg::Missing', name: 'Missing', resolution_state: 1, module_class: 5 }] })
    render(<I18nProvider><GraphInfoPage mode="nodes" ready packageFilter="" /></I18nProvider>)
    await waitFor(() => expect(screen.getByText('pkg.run')).toBeTruthy())
    fireEvent.click(screen.getByRole('tab', { name: messages['zh-CN'].unrsNodes }))

    await waitFor(() => expect(screen.getByText('pkg.Missing')).toBeTruthy())
    const headers = Array.from(document.querySelectorAll('thead th')).map((header) => header.textContent)
    expect(headers).toContain(messages['zh-CN'].moduleClass)
    expect(headers).toContain(messages['zh-CN'].resolutionState)
    expect(headers).toContain(messages['zh-CN'].declarationOrigin)
    const badgeTexts = Array.from(document.querySelectorAll('tbody td .badge')).map((badge) => badge.textContent || '')
    expect(badgeTexts).toContain(messages['zh-CN'].stateUnresolved)
  })

  it('requests the next UNRS node page', async () => {
    vi.mocked(loadNodes).mockResolvedValue(response)
    vi.mocked(loadUNRS)
      .mockResolvedValueOnce({ ...response, total: 2, total_pages: 2, items: [{ ...node, id: 'UNRS::pkg::MissingOne', name: 'MissingOne' }] })
      .mockResolvedValueOnce({ ...response, total: 2, page: 2, total_pages: 2, items: [{ ...node, id: 'UNRS::pkg::MissingTwo', name: 'MissingTwo' }] })
    render(<I18nProvider><GraphInfoPage mode="nodes" ready packageFilter="" /></I18nProvider>)
    await waitFor(() => expect(screen.getByText('pkg.run')).toBeTruthy())
    fireEvent.click(screen.getByRole('tab', { name: messages['zh-CN'].unrsNodes }))
    await waitFor(() => expect(screen.getByText('pkg.MissingOne')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: messages['zh-CN'].nextPage }))
    await waitFor(() => expect(screen.getByText('pkg.MissingTwo')).toBeTruthy())
    expect(vi.mocked(loadUNRS).mock.calls.at(-1)?.[3]?.page).toBe(2)
  })
})
