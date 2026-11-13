// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { loadGraphFilterCatalog, loadHotspots } from '../api'
import { I18nProvider } from '../i18n'
import type { HotspotResponse } from '../features/graph/types'
import { HotspotsPage } from './hotspots_page'

vi.mock('../api', () => ({ loadGraphFilterCatalog: vi.fn(), loadHotspots: vi.fn() }))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
  history.replaceState(null, '', '/')
})

vi.mocked(loadGraphFilterCatalog).mockResolvedValue({ node_kinds: ['function', 'method'], edge_kinds: ['calls'], callable_node_kinds: ['function', 'method'] })

const response: HotspotResponse = {
  available: true,
  hotspots: [{
    node: { id: 'node-1', name: 'Handle', qual_name: 'web.Handle', kind: 'function', file_path: 'web.go', start_line: 12, language: 'go' },
    score: 17,
    fan_in: 6,
    fan_out: 0,
    project_fan_out: 0,
    external_fan_out: 0,
    unknown_fan_out: 0,
    entrypoint_reachable: true,
    factors: ['fan_in', 'entrypoint_reachable'],
    factor_details: [
      { name: 'fan_in', value: 6, weight: 2, contribution: 12 },
      { name: 'project_fan_out', value: 0, weight: 1, contribution: 0 },
      { name: 'unknown_fan_out', value: 0, weight: 1, contribution: 0 },
      { name: 'external_fan_out', value: 0, weight: 1, transform: 'min(log2(1+value),3)', contribution: 0 },
      { name: 'entrypoint_reachable', value: 1, weight: 5, contribution: 5 },
    ],
  }],
  formula: 'score = 2*fan_in + project_fan_out + unknown_fan_out + min(log2(1+external_fan_out),3) + 5*entrypoint_reachable',
  score_version: 'v2',
  generated_at: '2026-08-26T00:00:00Z',
  filter: { limit: 25, page: 1, page_size: 25, sort_by: 'score', sort_order: 'desc' },
  limit: 25,
  total: 1,
  page: 1,
  page_size: 25,
  total_pages: 1,
  has_more: false,
  total_exact: true,
  truncated: false,
}

describe('HotspotsPage', () => {
  it('offers only function and method kinds supported by the hotspot contract', async () => {
    vi.mocked(loadGraphFilterCatalog).mockResolvedValueOnce({ node_kinds: ['function', 'method', 'closure'], edge_kinds: ['calls'], callable_node_kinds: ['function', 'method', 'closure'] })
    vi.mocked(loadHotspots).mockResolvedValue(response)
    render(<I18nProvider><HotspotsPage ready /></I18nProvider>)
    await waitFor(() => expect(screen.getByText('web.Handle')).toBeTruthy())
    expect(screen.queryByRole('checkbox', { name: '闭包' })).toBeNull()
    expect(screen.getByRole('checkbox', { name: '函数' })).toBeTruthy()
    expect(screen.getByRole('checkbox', { name: '方法' })).toBeTruthy()
  })

  it('defaults to local candidates and reloads with external symbols enabled', async () => {
    vi.mocked(loadHotspots).mockResolvedValue({ ...response, hotspots: [{ ...response.hotspots[0], external: true, node: { ...response.hotspots[0].node, module_class: 3 } }] })
    render(<I18nProvider><HotspotsPage ready /></I18nProvider>)
    await waitFor(() => expect(loadHotspots).toHaveBeenCalled())
    expect(vi.mocked(loadHotspots).mock.calls.at(-1)?.[2]?.includeExternal).toBe(false)
    fireEvent.click(screen.getByRole('checkbox', { name: '包含外部符号' }))
    await waitFor(() => expect(vi.mocked(loadHotspots).mock.calls.at(-1)?.[2]).toMatchObject({ includeExternal: true, page: 1 }))
    expect(screen.getByRole('columnheader', { name: '模块类别' })).toBeTruthy()
    expect(screen.getByRole('cell', { name: '标准库' }).querySelector('.badge.relation')?.textContent).toBe('标准库')
    expect(screen.queryByText('外部符号')).toBeNull()
  })

  it('renders explainable hotspot factors and location', async () => {
    vi.mocked(loadHotspots).mockResolvedValue(response)
    render(<I18nProvider><HotspotsPage ready /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('web.Handle')).toBeTruthy())
    expect(screen.queryByText('Handle')).toBeNull()
    expect(screen.getByText('web.go:12')).toBeTruthy()
    expect(screen.getByText('被调用 +12')).toBeTruthy()
    expect(screen.queryByText('评分版本')).toBeNull()
    expect(screen.queryByText('结果数')).toBeNull()
    expect(screen.queryByText('可达性扫描')).toBeNull()
    expect(screen.queryByText('计算时间')).toBeNull()
  })

  it('renders unavailable capability state', async () => {
    vi.mocked(loadHotspots).mockResolvedValue({ ...response, available: false, reason: 'unsupported', hotspots: [] })
    render(<I18nProvider><HotspotsPage ready /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('unsupported')).toBeTruthy())
  })

  it('renders truncation state and navigates to callers', async () => {
    vi.mocked(loadHotspots).mockResolvedValue({ ...response, truncated: true, truncation_reason: 'scan_budget' })
    render(<I18nProvider><HotspotsPage ready /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('结果因查询预算或数量限制而截断。')).toBeTruthy())
    fireEvent.click(screen.getByText('查看调用关系'))
    expect(new URL(location.href).search).toBe('?view=flow&flow_tab=callers&flow_caller_root_id=node-1')
  })

  it('paginates hotspot results and keeps the global rank', async () => {
    vi.mocked(loadHotspots)
      .mockResolvedValueOnce({ ...response, total: 200, total_pages: 2, has_more: true })
      .mockResolvedValueOnce({ ...response, page: 2, total: 200, total_pages: 2, has_more: false })
    render(<I18nProvider><HotspotsPage ready /></I18nProvider>)

    await waitFor(() => expect(screen.getByRole('button', { name: '下一页' })).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '下一页' }))
    await waitFor(() => expect(screen.getByText('26')).toBeTruthy())
    expect(loadHotspots).toHaveBeenLastCalledWith(null, '', expect.objectContaining({ page: 2, pageSize: 25 }))
  })

  it('renders query errors', async () => {
    vi.mocked(loadHotspots).mockRejectedValue(new Error('hotspot query failed'))
    render(<I18nProvider><HotspotsPage ready /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('hotspot query failed')).toBeTruthy())
  })

  it('reloads data when the graph context changes', async () => {
    vi.mocked(loadHotspots).mockResolvedValue(response)
    const { rerender } = render(<I18nProvider><HotspotsPage ready contextKey="project-a" /></I18nProvider>)
    await waitFor(() => expect(loadHotspots).toHaveBeenCalledTimes(1))

    rerender(<I18nProvider><HotspotsPage ready contextKey="project-b" /></I18nProvider>)
    await waitFor(() => expect(loadHotspots).toHaveBeenCalledTimes(2))
  })
})
