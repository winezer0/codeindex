import type { GraphProject } from '../features/workspace/types'

export type ProjectScopeFilter = Pick<GraphProject, 'scope_id' | 'workspace_id' | 'repo_prefix' | 'project_id'>

let activeProjectScope: ProjectScopeFilter | undefined

export class APIRequestError extends Error {
  constructor(message: string, readonly code: string, readonly status: number, readonly details = '') {
    super(message)
    this.name = 'APIRequestError'
  }
}

// describeAPIError preserves server diagnostics for API failures shown in the UI.
export function describeAPIError(cause: unknown): string {
  if (cause instanceof APIRequestError && cause.details.trim()) return `${cause.message}\n\n${cause.details.trim()}`
  if (cause instanceof Error) return cause.message
  return String(cause)
}

const defaultRequestTimeoutMs = 30_000

function requestSignal(signal?: AbortSignal | null, timeoutMs = defaultRequestTimeoutMs): { signal: AbortSignal; dispose: () => void } {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), timeoutMs)
  const abort = () => controller.abort()
  if (signal?.aborted) controller.abort()
  else signal?.addEventListener('abort', abort, { once: true })
  return {
    signal: controller.signal,
    dispose: () => {
      clearTimeout(timer)
      signal?.removeEventListener('abort', abort)
    },
  }
}

export function setProjectScope(scope?: ProjectScopeFilter): void {
  activeProjectScope = scope
}

// scopedPath applies the selected project identity to a graph query URL.
export function scopedPath(path: string, scope: ProjectScopeFilter | null = activeProjectScope ?? null, packageFilter = ''): string {
  const [pathname, queryString] = path.split('?', 2)
  const params = new URLSearchParams(queryString || '')
  if (scope) {
    if (scope.scope_id) params.set('scope_id', scope.scope_id)
    if (scope.workspace_id) params.set('workspace_id', scope.workspace_id)
    if (scope.repo_prefix) params.set('repo_prefix', scope.repo_prefix)
    if (scope.project_id) params.set('project_id', scope.project_id)
  }
  if (packageFilter) params.set('package', packageFilter)
  const query = params.toString()
  return query ? `${pathname}?${query}` : pathname
}

export async function request<T>(path: string, init?: RequestInit, timeoutMs = defaultRequestTimeoutMs): Promise<T> {
  const request = requestSignal(init?.signal, timeoutMs)
  try {
    const response = await fetch(path, { ...init, signal: request.signal })
    const body = await response.json().catch(() => ({}))
    if (!response.ok) {
      throw new APIRequestError(body.error || `Request failed (${response.status})`, body.code || 'request_failed', response.status, typeof body.details === 'string' ? body.details : '')
    }
    return body as T
  } finally {
    request.dispose()
  }
}

// currentProjectScope reads the scope selected by the workbench shell.
export function currentProjectScope(): ProjectScopeFilter | undefined { return activeProjectScope }
