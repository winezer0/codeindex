import type { Status, SemanticConfig, ProjectTask, GraphProject } from './types'
import { request } from '../../api/client'

export type ProjectAction = 'load' | 'auto' | 'rebuild'

export function getStatus(signal?: AbortSignal): Promise<Status> {
	return request('/api/codegraph/status', { signal })
}

export type RecentProjectStatus = { root: string; status: 'indexed' | 'unindexed' | 'deleted' }

// getRecentProjectStatuses checks saved project paths without loading their indexes.
export function getRecentProjectStatuses(roots: string[]): Promise<RecentProjectStatus[]> {
  return request('/api/codegraph/project/statuses', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ roots }) })
}

export function closeProject(signal?: AbortSignal): Promise<Status> {
  return request('/api/codegraph/project/close', { method: 'POST', signal })
}

export function startProjectTask(root: string, action: ProjectAction, includeTestFiles = false, semanticConfig: SemanticConfig = { enable_lsp: false, enable_scip: false, enable_ts_types: true, enable_go_analysis: true, enable_stdlib_callable_fallback: true }, signal?: AbortSignal): Promise<ProjectTask> {
  return request('/api/codegraph/project/tasks', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ root, action, include_test_files: includeTestFiles, semantic_config: semanticConfig }),
    signal,
  })
}

export function getProjectTask(id: string, signal?: AbortSignal): Promise<ProjectTask> {
  return request(`/api/codegraph/project/tasks/${encodeURIComponent(id)}`, { signal })
}

export function cancelProjectTask(id: string, signal?: AbortSignal): Promise<ProjectTask> {
  return request(`/api/codegraph/project/tasks/${encodeURIComponent(id)}/cancel`, { method: 'POST', signal })
}

export function getCodeIndexProjects(): Promise<GraphProject[]> {
  return request('/api/codegraph/codeindex/projects')
}

export type ServerPathBrowseKind = 'database' | 'directory' | 'file'
export type ServerPathLocation = { kind: 'home' | 'volume'; path: string }
export type ServerPathEntry = { name: string; path: string; kind: 'directory' | 'file' }
export type ServerPathListing = { path?: string; parent?: string; locations?: ServerPathLocation[]; entries: ServerPathEntry[] }

const serverPathBrowseTimeoutMs = 60_000

// browseServerPath lists server-side directories and allowed files for the picker.
export function browseServerPath(kind: ServerPathBrowseKind, path = '', signal?: AbortSignal): Promise<ServerPathListing> {
	const query = new URLSearchParams({ kind, path })
	return request(`/api/codegraph/project/browse?${query}`, { signal }, serverPathBrowseTimeoutMs)
}
