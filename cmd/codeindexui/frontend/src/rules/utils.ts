import type { Candidate } from './features/audit/types'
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

export function candidateSeverity(candidate: Candidate): string {
  return (candidate.severity || candidate.claimed_severity || 'info').toLowerCase()
}

export function candidateType(candidate: Candidate): string {
  return candidate.type || candidate.claimed_type || 'Unclassified'
}

export function evidenceByRole(candidate: Candidate, roles: string[]) {
  return (candidate.evidence || []).filter((item) => roles.includes(item.role))
}
