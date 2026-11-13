import { request } from '../../api/client'
import type { Status } from './types'
// getStatus reads the audit connection state.
export function getStatus(signal?: AbortSignal): Promise<Status> { return request('/api/security/status', { signal }) }
export type ProjectPathKind = 'directory' | 'file'
// pickProjectPath selects audit source input without indexing it.
export function pickProjectPath(kind: ProjectPathKind): Promise<{ selected: boolean; root?: string }> { return request(`/api/security/project/pick?kind=${kind}`) }
