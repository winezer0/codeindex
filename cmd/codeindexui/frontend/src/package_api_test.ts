import { afterEach, describe, expect, it, vi } from 'vitest'
import { loadPackageOptions, setProjectScope } from './api'

afterEach(() => {
  setProjectScope()
  vi.unstubAllGlobals()
})

describe('package options API', () => {
  it('loads package names for the selected scope', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"packages":["app/core"]}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)

    await expect(loadPackageOptions({ scope_id: 'scope-1', workspace_id: 'ws', repo_prefix: 'repo', project_id: '.' })).resolves.toEqual({ packages: ['app/core'] })
    expect(fetchMock).toHaveBeenCalledWith('/api/codegraph/packages?scope_id=scope-1&workspace_id=ws&repo_prefix=repo&project_id=.', expect.objectContaining({ signal: expect.any(AbortSignal) }))
  })
})
