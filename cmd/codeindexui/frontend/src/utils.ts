import type { GraphNode } from './features/graph/types'

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`
}

export function formatNumber(value?: number): string {
  return (value || 0).toLocaleString()
}

export function formatTimestamp(value: string | undefined, locale: string): string {
  if (!value) return ''
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString(locale, { dateStyle: 'short', timeStyle: 'medium' })
}

export function nodeLabel(node: GraphNode): string {
  if (node.id.startsWith('UNRS::')) return unrsNodeLabel(node)
  return node.qual_name || node.name || node.id
}

export function unrsNodeLabel(node: GraphNode): string {
  const parsed = parseNodeIdentity(node.id)
  const packageName = node.package === undefined ? (parsed.packageName || '<Unknown>') : (node.package.trim() || '<Unknown>')
  const rawName = node.name.replace(/^UNRS:\s*/, '').trim() || parsed.name || node.id
  return packageAndNameLabel(packageName, rawName)
}

export function edgeEndpointLabel(id: string): string {
  const parsed = parseNodeIdentity(id)
  if (parsed.unresolved) return packageAndNameLabel(parsed.packageName || '<Unknown>', parsed.name || parsed.qualName || id)
  return parsed.qualName || parsed.name || id
}

function packageAndNameLabel(packageName: string, name: string): string {
  const pkg = packageName.trim() || '<Unknown>'
  const symbol = name.trim()
  if (!symbol) return pkg
  if (symbol === pkg || symbol.startsWith(`${pkg}.`) || symbol.startsWith(`${pkg}::`)) return symbol
  return `${pkg}.${symbol}`
}

function parseNodeIdentity(id: string): { unresolved: boolean; name: string; qualName: string; packageName: string } {
  const unresolved = id.startsWith('UNRS::')
  if (!unresolved && !id.startsWith('NODE::')) return { unresolved: false, name: '', qualName: '', packageName: '' }
  const parts = splitNodeIdentity(id.slice(id.indexOf('::') + 2)).map((part) => part.replace(/^\[|\]$/g, ''))
  const fields = { unresolved, name: parts[1] || '', qualName: '', packageName: '' }
  for (const part of parts.slice(5)) {
    const separator = part.indexOf(':')
    if (separator < 0) continue
    const key = part.slice(0, separator)
    const value = part.slice(separator + 1)
    if (key === 'QualName') fields.qualName = value
    if (key === 'PkgName' || key === 'Package') fields.packageName = value
  }
  return fields
}

function splitNodeIdentity(value: string): string[] {
  const parts: string[] = []
  let current = ''
  let depth = 0
  for (let index = 0; index < value.length; index += 1) {
    const char = value[index]
    if (char === '[') depth += 1
    if (char === ']') depth = Math.max(0, depth - 1)
    if (char === ':' && value[index + 1] === ':' && depth === 0) {
      parts.push(current)
      current = ''
      index += 1
      continue
    }
    current += char
  }
  parts.push(current)
  return parts
}

export function queryNumber(name: string, fallback: number): number {
  const value = Number(new URLSearchParams(location.search).get(name))
  return Number.isFinite(value) && value > 0 ? value : fallback
}

export const DEFAULT_FLOW_DEPTH = 24
export const MAX_FLOW_DEPTH = 500

// clampFlowDepth keeps user-controlled traversal depth within the backend safety limit.
export function clampFlowDepth(value: number): number {
  return Math.min(MAX_FLOW_DEPTH, Math.max(1, Math.round(value)))
}

export function replaceQuery(name: string, value?: string | number): void {
  const url = new URL(location.href)
  if (value === undefined || value === '') url.searchParams.delete(name)
  else url.searchParams.set(name, String(value))
  history.replaceState(null, '', url)
}

export function replaceQueryList(name: string, values: string[]): void {
  const url = new URL(location.href)
  url.searchParams.delete(name)
  values.filter(Boolean).forEach((value) => url.searchParams.append(name, value))
  history.replaceState(null, '', url)
}
