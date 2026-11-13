// Public API surface composed from capability-specific clients.
export { APIRequestError, describeAPIError, request } from './api/client'
export { getStatus, type ProjectPathKind, pickProjectPath } from './features/workspace/api'
export { type SymbolQueryOptions, loadSymbol, loadSource } from './features/graph/api'
export { loadSecurityRules, type RuleTestReport, type RuleBatchStatus, type RuleBatchRun, type SavedRuleResult, saveSecurityRule, deleteSecurityRule, testSecurityRuleCases, startRuleBatchTests, getRuleBatchTests, cancelRuleBatchTests, runSecurityScan } from './features/audit/api'
