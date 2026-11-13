import { useEffect, useState } from 'react'

import { loadGraphFilterCatalog, type ProjectScopeFilter } from './api'
import { defaultFilterSelection, preferredNodeKinds } from './filter_defaults'
import type { GraphFilterCatalog } from './features/graph/types'

// useGraphFilterCatalog keeps every node/edge type filter backed by the active
// database scope instead of maintaining page-specific vocabularies.
export function useGraphFilterCatalog(ready: boolean, scope?: ProjectScopeFilter, packageFilter = '', contextKey = ''): { catalog?: GraphFilterCatalog; error: string } {
  const [catalog, setCatalog] = useState<GraphFilterCatalog>()
  const [error, setError] = useState('')

  useEffect(() => {
    if (!ready) {
      setCatalog(undefined)
      return
    }
    const controller = new AbortController()
    setCatalog(undefined)
    setError('')
    loadGraphFilterCatalog(scope, packageFilter, controller.signal)
      .then(setCatalog)
      .catch((cause) => { if ((cause as Error).name !== 'AbortError') setError((cause as Error).message) })
    return () => controller.abort()
  }, [ready, scope?.scope_id, scope?.workspace_id, scope?.repo_prefix, scope?.project_id, packageFilter, contextKey])

  return { catalog, error }
}

export function catalogSelection(catalog: GraphFilterCatalog, requested: string[]): string[] {
  const available = new Set(catalog.node_kinds)
  if (requested.length > 0) return requested.filter((kind) => available.has(kind))
  return defaultFilterSelection(catalog.node_kinds, preferredNodeKinds)
}
