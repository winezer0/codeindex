// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { App } from './app'
import { StrictMode } from 'react'
import { getProjectTask, getStatus, startProjectTask } from './api'

vi.mock('./api', async (original) => ({ ...(await original<typeof import('./api')>()), getStatus: vi.fn().mockResolvedValue({ ready: false }), startProjectTask: vi.fn(), getProjectTask: vi.fn(() => new Promise(() => {})) }))

afterEach(() => { cleanup(); vi.clearAllMocks(); vi.mocked(getStatus).mockResolvedValue({ ready: false }); localStorage.clear(); history.replaceState(null, '', '/') })

it.each(['queued', 'running', 'cancelling', 'ready'] as const)('restores %s on refresh without resubmitting a project task', async (state) => {
  history.replaceState(null, '', '/?project=C%3A%2Fproject')
  vi.mocked(getStatus).mockResolvedValue({ ready: state === 'ready', root: 'C:/project', ...(state === 'ready' ? {} : { task: { id: 'active', state, root: 'C:/project', action: 'load', include_test_files: false, semantic_config: { enable_lsp: false, enable_scip: false, enable_ts_types: false, enable_go_analysis: false, enable_stdlib_callable_fallback: false }, started_at: new Date().toISOString() } }) })
  render(<StrictMode><App /></StrictMode>)
  if (state === 'ready') {
    await waitFor(() => expect((document.querySelector('.active-context select') as HTMLSelectElement).value).toBe('C:/project'))
  } else {
    await waitFor(() => expect(getProjectTask).toHaveBeenCalledWith('active', expect.any(AbortSignal)), { timeout: 2000 })
  }
  expect(startProjectTask).not.toHaveBeenCalled()
})

it('loads an unloaded URL project only once under StrictMode', async () => {
  history.replaceState(null, '', '/?project=C%3A%2Fproject')
  vi.mocked(startProjectTask).mockRejectedValue(new Error('Fixture load failed'))
  render(<StrictMode><App /></StrictMode>)
  await screen.findByText('Fixture load failed')
  expect(startProjectTask).toHaveBeenCalledTimes(1)
})

it('shows the server project when this browser has no saved projects', async () => {
  vi.mocked(getStatus).mockResolvedValueOnce({ ready: true, root: 'C:/projects/server-project' })
  render(<App />)
  await waitFor(() => {
    const select = document.querySelector('.active-context select') as HTMLSelectElement
    expect(select.value).toBe('C:/projects/server-project')
    expect(select.selectedOptions[0].textContent).toBe('server-project')
  })
})

it('offers graph navigation and the shared rule workbench', async () => {
  render(<App />)
  await waitFor(() => expect(screen.getByText('codeindexui')).toBeTruthy())
  expect(document.querySelector('#aisast-navigation')).toBeNull()
  expect(screen.getByRole('button', { name: 'Rule Management' })).toBeTruthy()
  const ruleNavigation = document.querySelector('#rule-audit-navigation') as HTMLElement
  expect(within(ruleNavigation).getByRole('button', { name: 'Rule Audit' }).querySelector('svg')).not.toBeNull()
  expect(within(ruleNavigation).getByRole('button', { name: 'Rule Management' }).querySelector('svg')).not.toBeNull()
  const ruleGroup = document.querySelector('button[aria-controls="rule-audit-navigation"]') as HTMLButtonElement
  fireEvent.click(ruleGroup)
  expect(document.querySelector('#rule-audit-navigation')).toBeNull()
  expect(localStorage.getItem('codeindexui.rules.expanded')).toBe('false')
  fireEvent.click(ruleGroup)
  expect(document.querySelector('#codegraph-navigation')?.textContent).not.toContain('Security Audit')
  expect(screen.queryByRole('link', { name: /Code audit/i })).toBeNull()
  expect(document.querySelector('.sidebar a')).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'CodeGraph' }))
  expect(document.querySelector('#codegraph-navigation')).toBeNull()
  expect(localStorage.getItem('codeindexui.codegraph.expanded')).toBe('false')
})

it('shows the shared project header on rule audit without graph filters', async () => {
  history.replaceState(null, '', '/?view=security')
  vi.mocked(getStatus).mockResolvedValue({ ready: true, root: 'C:/projects/server-project' })
  render(<App />)
  await waitFor(() => expect((screen.getByRole('combobox', { name: 'Select project' }) as HTMLSelectElement).value).toBe('C:/projects/server-project'))
  expect(document.querySelector('.topbar .connection')?.textContent).toBe('Connected')
  expect(document.querySelector('.topbar .scope-context')).toBeNull()
  expect(document.querySelector('.topbar .package-filter')).toBeNull()
  const auditActions = await waitFor(() => {
    const actions = document.querySelector('.security-run-actions')
    expect(actions).not.toBeNull()
    return actions as HTMLElement
  })
  const manageRules = within(auditActions).getByRole('button', { name: 'Rule Management' })
  expect(manageRules.nextElementSibling?.classList.contains('security-rule-filter')).toBe(true)
  fireEvent.click(manageRules)
  expect(new URLSearchParams(location.search).get('view')).toBe('rules')
  expect(document.querySelector('.topbar .connection')?.textContent).toBe('Connected')
  expect((screen.getByRole('combobox', { name: 'Select project' }) as HTMLSelectElement).value).toBe('C:/projects/server-project')
  expect(document.querySelector('.topbar .scope-context')).toBeNull()
})

it('restores graph deep links and rejects audit views', async () => {
  history.replaceState(null, '', '/?view=aisast-audit')
  render(<App />)
  await waitFor(() => expect(document.querySelector('.project-page')).not.toBeNull())
  expect(document.querySelector('.sidebar')?.textContent).not.toContain('AI Code Audit')
})
