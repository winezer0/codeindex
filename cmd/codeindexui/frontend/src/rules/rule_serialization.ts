import type { SecurityRule } from './features/audit/types'

type RuleFile = { rules: SecurityRule[] }

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function scalar(value: unknown): string {
  if (value === null || value === undefined) return 'null'
  if (typeof value !== 'string') return String(value)
  if (value === '' || /^\s|\s$/.test(value) || /[\n\r\t:#{}\u005B\u005D,&*!|>'"%@`]/.test(value) || /^(?:true|false|null|~|-?(?:0|[1-9]\d*)(?:\.\d+)?)$/i.test(value)) return JSON.stringify(value)
  return value
}

// toYaml serializes rule-shaped JSON values without adding a runtime dependency.
export function toYaml(value: unknown, indent = 0): string {
  const padding = ' '.repeat(indent)
  if (Array.isArray(value)) {
    if (value.length === 0) return `${padding}[]`
    return value.map((item) => Array.isArray(item) || isRecord(item) ? `${padding}-\n${toYaml(item, indent + 2)}` : `${padding}- ${scalar(item)}`).join('\n')
  }
  if (isRecord(value)) {
    const entries = Object.entries(value).filter(([, item]) => item !== undefined)
    if (entries.length === 0) return `${padding}{}`
    return entries.map(([key, item]) => (Array.isArray(item) && item.length > 0) || (isRecord(item) && Object.keys(item).length > 0) ? `${padding}${key}:\n${toYaml(item, indent + 2)}` : `${padding}${key}: ${toYaml(item)}`).join('\n')
  }
  return `${padding}${scalar(value)}`
}

// serializeRuleFile encodes a scanner-compatible rule file.
export function serializeRuleFile(rule: SecurityRule, format: 'json' | 'yaml'): string {
  const { builtin_base_revision: _baseRevision, builtin_changed: _builtinChanged, builtin_revision: _builtinRevision, disabled: _disabled, origin: _origin, overridden: _overridden, revision: _revision, content_hash: _contentHash, ...definition } = rule
  const value: RuleFile = { rules: [definition] }
  return format === 'yaml' ? `${toYaml(value)}\n` : `${JSON.stringify(value, null, 2)}\n`
}

// downloadRuleFile exports a scanner-compatible rule file.
export function downloadRuleFile(rule: SecurityRule, format: 'json' | 'yaml'): void {
  const content = serializeRuleFile(rule, format)
  const blob = new Blob([content], { type: format === 'yaml' ? 'application/yaml;charset=utf-8' : 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `${safeFilename(rule.name)}.${format === 'yaml' ? 'yaml' : 'json'}`
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

function safeFilename(value: string): string {
  return value.trim().replace(/[^a-zA-Z0-9._-]+/g, '-') || 'security-rule'
}
