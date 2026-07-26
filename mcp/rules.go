package mcp

import "sort"

// DefaultSensitiveAPIRules 返回内置敏感 API 规则。
//
// 返回值：
//   - []SensitiveAPIRule：当前注册表中的 sink 规则。
func DefaultSensitiveAPIRules() []SensitiveAPIRule { return sensitiveRules() }

func sensitiveRules() []SensitiveAPIRule {
	return []SensitiveAPIRule{
		{ID: "go-exec-command", Name: "Command", Kind: "function", Risk: "high", Category: "command_execution"},
		{ID: "generic-system", Name: "system", Kind: "function", Risk: "high", Category: "command_execution"},
		{ID: "generic-exec", Name: "exec", Kind: "function", Risk: "high", Category: "command_execution"},
		{ID: "generic-eval", Name: "eval", Kind: "function", Risk: "high", Category: "code_execution"},
		{ID: "sql-query", Name: "Query", Kind: "method", Risk: "medium", Category: "sql_execution"},
		{ID: "sql-query-context", Name: "QueryContext", Kind: "method", Risk: "medium", Category: "sql_execution"},
		{ID: "sql-exec", Name: "Exec", Kind: "method", Risk: "medium", Category: "sql_execution"},
		{ID: "sql-exec-context", Name: "ExecContext", Kind: "method", Risk: "medium", Category: "sql_execution"},
		{ID: "file-open", Name: "Open", Kind: "function", Risk: "medium", Category: "file_access"},
		{ID: "file-open-file", Name: "OpenFile", Kind: "function", Risk: "medium", Category: "file_access"},
	}
}

// ListAuditRules 列出当前注册的审计规则。
//
// 入参：
//   - req：可选规则类型过滤条件。
//
// 返回值：
//   - ListAuditRulesResult：稳定排序的规则列表。
//   - error：当前实现不产生运行时错误。
func (s *Service) ListAuditRules(req ListAuditRulesRequest) (ListAuditRulesResult, error) {
	rules := make([]AuditRule, 0)
	if req.RuleType == "" || req.RuleType == "sink" {
		for _, rule := range sensitiveRules() {
			rules = append(rules, AuditRule{ID: rule.ID, Name: rule.Name, Kind: rule.Kind, RuleType: "sink", Risk: rule.Risk, Category: rule.Category})
		}
	}
	sort.SliceStable(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	return ListAuditRulesResult{Rules: rules}, nil
}
