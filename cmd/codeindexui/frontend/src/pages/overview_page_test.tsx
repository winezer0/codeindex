// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { loadStats } from '../api'
import { I18nProvider } from '../i18n'
import type { Status } from '../features/workspace/types'
import { OverviewPage } from './overview_page'

vi.mock('../api', () => ({ loadStats: vi.fn() }))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('OverviewPage', () => {
  it('renders the database file size', () => {
    vi.mocked(loadStats).mockResolvedValue({ total_nodes: 1, total_edges: 0, node_kinds: {}, languages: {}, file_count: 0, source_size: 0 })
    const status: Status = {
      ready: true,
      root: 'C:/repo',
      database_size: 1536,
      stats: { total_nodes: 1, total_edges: 0, node_kinds: {}, languages: {} },
    }
    render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    expect(screen.getByText('数据库大小')).toBeTruthy()
    expect(screen.getByText('1.5 KB')).toBeTruthy()
  })

  it('renders project scale metrics in the product-defined order', async () => {
    vi.mocked(loadStats).mockResolvedValue({
      total_nodes: 52, total_edges: 122, file_count: 6, source_size: 1229,
      package_count: 7, internal_package_count: 4, stdlib_call_package_count: 3,
      dependency_call_package_count: 0, entrypoint_count: 3, isolated_node_count: 0,
      source_node_count: 9, sink_node_count: 10,
      node_kinds: {}, languages: {},
    })
    const status: Status = { ready: true, root: 'C:/repo', database_size: 507904 }

    render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('全部已识别包')).toBeTruthy())
    const section = screen.getByRole('heading', { name: '项目规模' }).closest('section')
    const labels = Array.from(section!.querySelectorAll('.metric > span')).map((item) => item.textContent)
    expect(labels).toEqual([
      '源码大小', '数据库大小', '文件', '全部已识别包', '项目内包', '标准库调用包',
      '第三方依赖包', '代码入口', '节点', '边', '无入边节点', '无出边节点', '孤立节点', 'UNRS目标节点',
    ])
  })

  it('renders the database index time beside the project path', () => {
    const indexedAt = '2026-09-03T12:34:56Z'
    vi.mocked(loadStats).mockResolvedValue({ total_nodes: 1, total_edges: 0, node_kinds: {}, languages: {}, file_count: 0, source_size: 0, indexed_at: indexedAt })
    const status: Status = { ready: true, root: 'C:/repo', indexed_at: indexedAt }

    const { container } = render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    expect(container.querySelector('.overview-project-path time')?.getAttribute('dateTime')).toBe(indexedAt)
  })

  it('renders every observed node kind', async () => {
    const nodeKinds = Object.fromEntries(Array.from({ length: 17 }, (_, index) => [`kind_${index + 1}`, 17 - index]))
    vi.mocked(loadStats).mockResolvedValue({ total_nodes: 153, total_edges: 0, node_kinds: nodeKinds, languages: {}, file_count: 0, source_size: 0 })
    const status: Status = { ready: true, root: 'C:/repo', stats: { total_nodes: 0, total_edges: 0, node_kinds: {}, languages: {} } }

    render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('kind_17')).toBeTruthy())
  })

  it('sorts node kinds by count and then name', async () => {
    vi.mocked(loadStats).mockResolvedValue({
      total_nodes: 5,
      total_edges: 0,
      node_kinds: { zeta: 2, alpha: 2, beta: 1 },
      languages: {},
      file_count: 0,
      source_size: 0,
    })
    const status: Status = { ready: true, root: 'C:/repo', stats: { total_nodes: 0, total_edges: 0, node_kinds: {}, languages: {} } }

    render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('alpha')).toBeTruthy())
    const section = screen.getByRole('heading', { name: '按节点类型统计' }).closest('section')
    expect(section).not.toBeNull()
    const labels = Array.from(section!.querySelectorAll('span[title]')).map((item) => item.getAttribute('title'))
    expect(labels).toEqual(['alpha', 'zeta', 'beta'])
  })

  it('shows unknown node kinds', async () => {
    vi.mocked(loadStats).mockResolvedValue({
      total_nodes: 1,
      total_edges: 0,
      node_kinds: { legacy: 1 },
      languages: {},
      file_count: 0,
      source_size: 0,
      unknown_node_kinds: ['legacy'],
    })
    const status: Status = { ready: true, root: 'C:/repo', stats: { total_nodes: 0, total_edges: 0, node_kinds: {}, languages: {} } }

    render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    await waitFor(() => expect(document.querySelector('.notice')?.textContent).toContain('legacy'))
  })

  it('calculates edge coverage from the complete quality edge set', async () => {
    vi.mocked(loadStats).mockResolvedValue({
      total_nodes: 10,
      total_edges: 10,
      package_count: 3,
      internal_package_count: 1,
      stdlib_call_package_count: 1,
      dependency_call_package_count: 1,
      package_stats_exact: true,
      resolved_edge_count: 13,
      unresolved_edge_count: 1,
      candidate_evidence_edge_count: 1,
      call_edge_total: 4,
      resolved_call_edge_count: 3,
      unresolved_call_edge_count: 1,
	  exact_catalog_resolved_edge_count: 8,
	  callable_fallback_resolved_edge_count: 2,
      edge_quality_exact: true,
      node_kinds: {},
      languages: {},
    })
    const status: Status = { ready: true, root: 'C:/repo', stats: { total_nodes: 0, total_edges: 0, node_kinds: {}, languages: {} } }

    render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('93%')).toBeTruthy())
    expect(screen.getByText('75%')).toBeTruthy()
    const edgeHelp = screen.getByRole('button', { name: /关联边解析率/ })
    fireEvent.click(edgeHelp)
    expect(document.getElementById(edgeHelp.getAttribute('aria-describedby') || '')?.textContent).toContain('13/14=93%')
    expect(screen.getByText('关联边解析率')).toBeTruthy()
    expect(screen.queryByText('调用边')).toBeNull()
    expect(screen.getByText('已解析调用流边')).toBeTruthy()
    expect(screen.getByText('未解析调用流边')).toBeTruthy()
    expect(screen.getByText('调用流解析率')).toBeTruthy()
    expect(screen.getByText('含候选未解析边')).toBeTruthy()
    expect(screen.getByText('无候选未解析边')).toBeTruthy()
	    expect(screen.getByText('stdlib兜底解析率')).toBeTruthy()
    expect(screen.getByRole('heading', { name: '解析质量' })).toBeTruthy()
    expect(screen.queryByRole('heading', { name: '调用边质量' })).toBeNull()
    expect(screen.queryByRole('heading', { name: '解析可信度' })).toBeNull()
    expect(screen.getByText('全部已识别包')).toBeTruthy()
    expect(screen.getByText('标准库调用包')).toBeTruthy()
    expect(screen.getByText('第三方依赖包')).toBeTruthy()
  })

  it.each([
    [94, 'danger'], [95, 'warning'], [99, 'warning'], [100, 'info'],
  ])('colors edge coverage at %d%% as %s', async (coverage, tone) => {
    vi.mocked(loadStats).mockResolvedValue({
      total_nodes: 1, total_edges: 100, resolved_edge_count: coverage, unresolved_edge_count: 100 - coverage,
      edge_quality_exact: true, node_kinds: {}, languages: {},
    })
    const status: Status = { ready: true, root: 'C:/repo' }

    render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('关联边解析率')).toBeTruthy())
    expect(screen.getByText('关联边解析率').closest('.metric')?.classList.contains(tone)).toBe(true)
  })

  it('does not present inexact edge quality as a percentage', async () => {
    vi.mocked(loadStats).mockResolvedValue({
      total_nodes: 10,
      total_edges: 10,
      resolved_edge_count: 9,
      unresolved_edge_count: 1,
      edge_quality_exact: false,
      node_kinds: {},
      languages: {},
    })
    const status: Status = { ready: true, root: 'C:/repo' }

    render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('边质量统计不完整，暂不显示覆盖率。')).toBeTruthy())
    expect(screen.queryByText('90%')).toBeNull()
  })

  it('shows zero candidate-gap ratios and UNRS nodes when there are no unresolved edges', async () => {
    vi.mocked(loadStats).mockResolvedValue({
      total_nodes: 2,
      total_edges: 1,
      resolved_edge_count: 1,
      unresolved_edge_count: 0,
      unrs_target_node_count: 0,
      edge_quality_exact: true,
      node_kinds: {},
      languages: {},
    })
    const status: Status = { ready: true, root: 'C:/repo' }

    render(<I18nProvider><OverviewPage status={status} /></I18nProvider>)

    await waitFor(() => expect(screen.getByText('UNRS目标节点')).toBeTruthy())
    expect(screen.getAllByText('0%').length).toBeGreaterThanOrEqual(2)
  })

})
