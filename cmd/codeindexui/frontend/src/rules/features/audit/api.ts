import type { SecurityRule, PathRetention, ScanResponse } from './types'
import { request } from '../../api/client'

export function loadSecurityRules(signal?: AbortSignal): Promise<{ rules: SecurityRule[]; edge_kinds?: string[]; languages?: string[]; severities?: string[]; policy?: RulePolicy; category_contracts?: Record<string, string[]> }> {
  return request('/api/security/rules', { signal })
}

export type RuleTestReport = { rule_name: string; passed: boolean; duration_ms: number; cases: { name: string; expect: string; matched: boolean; passed: boolean; finding_count: number; error?: string }[] }

export type RuleBatchStatus = 'pending' | 'running' | 'passed' | 'failed' | 'error' | 'skipped' | 'canceled'

export type RuleBatchRun = {
  id: string
  state: 'running' | 'cancelling' | 'completed' | 'canceled'
  started_at: string
  finished_at?: string
  workers: number
  elapsed_ms: number
  estimated_total_ms: number
  counts: { total: number; completed: number; passed: number; failed: number; error: number; skipped: number; canceled: number }
  results: { id: string; name: string; revision: string; status: RuleBatchStatus; error?: string; report?: RuleTestReport }[]
}

export type SavedRuleResult = { entry: { rule: SecurityRule; origin: string; revision: string }; test_report?: RuleTestReport; test_error?: string }

function ruleDefinition(rule: SecurityRule): SecurityRule {
  const { builtin_base_revision: _baseRevision, builtin_changed: _builtinChanged, builtin_revision: _builtinRevision, disabled: _disabled, origin: _origin, overridden: _overridden, revision: _revision, content_hash: _contentHash, ...definition } = rule
  return definition
}

export function saveSecurityRule(rule: SecurityRule): Promise<SavedRuleResult> {
  const path = rule.id && rule.revision ? `/api/security/rules/${encodeURIComponent(rule.id)}` : '/api/security/rules'
  return request(path, { method: rule.id && rule.revision ? 'PUT' : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ rule: ruleDefinition(rule), revision: rule.revision || '' }) }, 120_000)
}

export function deleteSecurityRule(rule: SecurityRule): Promise<{ deleted: boolean }> {
  return request(`/api/security/rules/${encodeURIComponent(rule.id || '')}?revision=${encodeURIComponent(rule.revision || '')}`, { method: 'DELETE' })
}

export function testSecurityRuleCases(rule: SecurityRule, caseIndex?: number): Promise<RuleTestReport> {
  return request('/api/security/rules/test-cases', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ rule: ruleDefinition(rule), case_index: caseIndex }) }, 120_000)
}

export function startRuleBatchTests(rules: { id: string; revision: string }[]): Promise<RuleBatchRun> {
  return request('/api/security/rules/batch-tests', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ rules }) })
}

export function getRuleBatchTests(id: string): Promise<RuleBatchRun> {
  return request(`/api/security/rules/batch-tests/${encodeURIComponent(id)}`)
}

export function cancelRuleBatchTests(id: string): Promise<RuleBatchRun> {
  return request(`/api/security/rules/batch-tests/${encodeURIComponent(id)}/cancel`, { method: 'POST' })
}

export function runSecurityScan(ruleIDs?: string[], pathRetention?: PathRetention, signal?: AbortSignal, rules: SecurityRule[] = []): Promise<ScanResponse> {
  const payload: { rule_ids?: string[]; path_retention?: PathRetention; rules?: SecurityRule[] } = {}
  if (ruleIDs !== undefined) payload.rule_ids = ruleIDs
  if (pathRetention) payload.path_retention = pathRetention
  if (rules.length > 0) payload.rules = rules
  const body = Object.keys(payload).length > 0 ? JSON.stringify(payload) : undefined
  return request('/api/security/scan', { method: 'POST', body, headers: body ? { 'Content-Type': 'application/json' } : undefined, signal }, 120_000)
}

export type RulePolicy = { builtin_enabled: boolean; disabled_ids: string[]; revision: string }

// loadBuiltinRule retrieves the original definition independently of user replacements.
export function loadBuiltinRule(id: string): Promise<SavedRuleResult> {
  return request(`/api/security/builtin-rules/${encodeURIComponent(id)}`)
}

// saveRulePolicy updates process-local source selection for subsequent tasks.
export function saveRulePolicy(policy: RulePolicy): Promise<RulePolicy> {
  return request('/api/security/rule-policy', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(policy) })
}
