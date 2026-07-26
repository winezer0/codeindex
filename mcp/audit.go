package mcp

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// DefaultSensitiveAPIRules 返回内置敏感 API 规则。
//
// 入参：无。
//
// 返回值：
//   - []SensitiveAPIRule：默认 source/sink 审计入口使用的敏感 API 列表。
func DefaultSensitiveAPIRules() []SensitiveAPIRule {
	return defaultSensitiveRules()
}

// AuditSensitiveAPI 搜索敏感 API，并返回调用者和邻接边证据。
//
// 入参：
//   - req：可选规则列表和返回数量限制。
//
// 返回值：
//   - AuditSensitiveAPIResult：敏感 API 命中结果。
//   - error：当前实现不产生运行时错误，保留返回值便于 MCP handler 统一处理。
func (s *Service) AuditSensitiveAPI(req AuditSensitiveAPIRequest) (AuditSensitiveAPIResult, error) {
	rules := req.Rules
	if len(rules) == 0 {
		rules = defaultSensitiveRules()
	}
	limit := clampLimit(req.Limit)
	findings := make([]SensitiveAPIFinding, 0, limit)
	seen := make(map[string]bool, limit)
	for _, rule := range rules {
		nodes := s.findRuleNodes(rule, limit*2)
		for _, n := range nodes {
			key := rule.ID + "\x00" + n.ID
			if seen[key] || !isSensitiveNode(n, []SensitiveAPIRule{rule}) {
				continue
			}
			seen[key] = true
			findings = append(findings, s.sensitiveFinding(rule, n))
			if len(findings) >= limit {
				return AuditSensitiveAPIResult{Findings: findings}, nil
			}
		}
	}
	sort.SliceStable(findings, func(i, j int) bool {
		left := riskRank(findings[i].Rule.Risk)
		right := riskRank(findings[j].Rule.Risk)
		if left != right {
			return left > right
		}
		return findings[i].Sink.ID < findings[j].Sink.ID
	})
	return AuditSensitiveAPIResult{Findings: findings}, nil
}

func (s *Service) findRuleNodes(rule SensitiveAPIRule, limit int) []*basetypes.Node {
	nodes := append([]*basetypes.Node{}, s.store.FindNodesByName(rule.Name)...)
	if len(nodes) == 0 {
		nodes = append(nodes, s.store.FindNodesByNameContaining(rule.Name, limit)...)
	}
	sortNodes(nodes)
	return nodes
}

func (s *Service) sensitiveFinding(rule SensitiveAPIRule, n *basetypes.Node) SensitiveAPIFinding {
	inEdges := s.store.GetInEdges(n.ID)
	outEdges := s.store.GetOutEdges(n.ID)
	return SensitiveAPIFinding{
		Rule:     rule,
		Sink:     nodeInfo(n),
		Callers:  s.nodesFromEdges(inEdges, true, basetypes.EdgeCalls, 20),
		InEdges:  edgeInfos(inEdges, 40, nil),
		OutEdges: edgeInfos(outEdges, 40, nil),
	}
}

func isSensitiveNode(n *basetypes.Node, rules []SensitiveAPIRule) bool {
	if n == nil {
		return false
	}
	for _, rule := range rules {
		if rule.Name != n.Name {
			continue
		}
		if rule.Kind != "" && rule.Kind != n.Kind {
			continue
		}
		return true
	}
	return false
}

func riskRank(risk string) int {
	switch risk {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func defaultSensitiveRules() []SensitiveAPIRule {
	return []SensitiveAPIRule{
		{ID: "go-exec-command", Name: "Command", Kind: basetypes.KindFunction, Risk: "high", Category: "command_execution"},
		{ID: "generic-system", Name: "system", Kind: basetypes.KindFunction, Risk: "high", Category: "command_execution"},
		{ID: "generic-exec", Name: "exec", Kind: basetypes.KindFunction, Risk: "high", Category: "command_execution"},
		{ID: "generic-eval", Name: "eval", Kind: basetypes.KindFunction, Risk: "high", Category: "code_execution"},
		{ID: "sql-query", Name: "Query", Kind: basetypes.KindMethod, Risk: "medium", Category: "sql_execution"},
		{ID: "sql-query-context", Name: "QueryContext", Kind: basetypes.KindMethod, Risk: "medium", Category: "sql_execution"},
		{ID: "sql-exec", Name: "Exec", Kind: basetypes.KindMethod, Risk: "medium", Category: "sql_execution"},
		{ID: "sql-exec-context", Name: "ExecContext", Kind: basetypes.KindMethod, Risk: "medium", Category: "sql_execution"},
		{ID: "file-open", Name: "Open", Kind: basetypes.KindFunction, Risk: "medium", Category: "file_access"},
		{ID: "file-open-file", Name: "OpenFile", Kind: basetypes.KindFunction, Risk: "medium", Category: "file_access"},
	}
}
