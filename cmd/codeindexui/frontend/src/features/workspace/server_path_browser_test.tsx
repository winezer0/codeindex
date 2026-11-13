// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { ServerPathBrowser } from './server_path_browser'

afterEach(() => { cleanup(); vi.unstubAllGlobals() })

describe('ServerPathBrowser', () => {
  it('navigates directories and selects the current directory', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ path: '/repo', parent: '/', entries: [{ name: 'src', path: '/repo/src', kind: 'directory' }] })))
      .mockResolvedValueOnce(new Response(JSON.stringify({ path: '/repo/src', parent: '/repo', entries: [] })))
    vi.stubGlobal('fetch', fetchMock)
    const onSelect = vi.fn()
    render(<ServerPathBrowser kind="directory" initialPath="/repo" onBusyChange={() => undefined} onClose={() => undefined} onSelect={onSelect} />)

    fireEvent.click(await screen.findByRole('button', { name: 'src' }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
    fireEvent.click(await screen.findByRole('button', { name: 'Select this directory' }))

    expect(onSelect).toHaveBeenCalledWith('/repo/src')
  })

  it('selects the project directory containing a database file', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      path: '/repo', parent: '/', entries: [{ name: 'codeindex.sqlite', path: '/repo/codeindex.sqlite', kind: 'file' }],
    }))))
    const onSelect = vi.fn()
    render(<ServerPathBrowser kind="database" initialPath="/repo" onBusyChange={() => undefined} onClose={() => undefined} onSelect={onSelect} />)

    fireEvent.click(await screen.findByRole('button', { name: 'codeindex.sqlite' }))
    expect(onSelect).toHaveBeenCalledWith('/repo')
  })

  it('returns the selected file path in generic file mode', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      path: '/repo', parent: '/', entries: [{ name: 'main.go', path: '/repo/main.go', kind: 'file' }],
    }))))
    const onSelect = vi.fn()
    render(<ServerPathBrowser kind="file" initialPath="/repo" onBusyChange={() => undefined} onClose={() => undefined} onSelect={onSelect} />)

    fireEvent.click(await screen.findByRole('button', { name: 'main.go' }))
    expect(onSelect).toHaveBeenCalledWith('/repo/main.go')
  })
})
