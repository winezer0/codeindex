// Package graphql 提供 GraphQL 查询接口契约提取功能。
package graphql

import (
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// GraphQLExtractor 检测 GraphQL schema 定义和查询操作。
type GraphQLExtractor struct{}

var _ contracts2.Extractor = (*GraphQLExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *GraphQLExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python", "java", "kotlin"}
}

// Extract 扫描源码中的 GraphQL 模式并返回契约。
func (e *GraphQLExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	lang := detectLanguage(filePath)
	if lang == "" {
		return nil
	}

	var out []contracts2.Contract
	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes := filterFileNodes(filePath, nodes)
	sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

	// GraphQL schema definition
	schemaRe := regexp.MustCompile(`(?s)type\s+(Query|Mutation|Subscription)\s*\{([^}]*)\}`)
	typeRe := regexp.MustCompile(`(?m)^\s+(\w+)\s*[\(:]`)

	for _, schemaMatch := range schemaRe.FindAllStringSubmatchIndex(text, -1) {
		typeName := text[schemaMatch[2]:schemaMatch[3]]
		body := text[schemaMatch[4]:schemaMatch[5]]

		for _, fieldMatch := range typeRe.FindAllStringSubmatchIndex(body, -1) {
			fieldName := body[fieldMatch[2]:fieldMatch[3]]

			contractID := contracts2.MakeContractID(contracts2.ContractGraphQL, fieldName, fieldName, typeName, "")
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractGraphQL,
				Role:      contracts2.RoleProvider,
				FilePath:  filePath,
				Meta:      map[string]any{"type": typeName, "field": fieldName},
				Confidence: 0.9,
			})
		}
	}

	// GraphQL query/mutation 消费方
	if lang == "go" || lang == "typescript" || lang == "javascript" {
		queryRe := regexp.MustCompile(`(?:query|mutation|subscription)\s+(\w+)`)
		for _, m := range queryRe.FindAllStringSubmatchIndex(text, -1) {
			opName := text[m[2]:m[3]]
			lineNum := lineAtOffset(lines, m[0])
			symbolID := findEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts2.MakeContractID(contracts2.ContractGraphQL, opName, opName, "", "")
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractGraphQL,
				Role:      contracts2.RoleConsumer,
				SymbolID:  symbolID,
				FilePath:  filePath,
				Line:      lineNum,
				Meta:      map[string]any{"operation": opName},
				Confidence: 0.7,
			})
		}
	}

	return out
}

func detectLanguage(filePath string) string {
	switch {
	case strings.HasSuffix(filePath, ".go"):
		return "go"
	case strings.HasSuffix(filePath, ".ts"), strings.HasSuffix(filePath, ".tsx"):
		return "typescript"
	case strings.HasSuffix(filePath, ".js"), strings.HasSuffix(filePath, ".jsx"):
		return "javascript"
	case strings.HasSuffix(filePath, ".py"):
		return "python"
	case strings.HasSuffix(filePath, ".java"):
		return "java"
	case strings.HasSuffix(filePath, ".kt"), strings.HasSuffix(filePath, ".kts"):
		return "kotlin"
	case strings.HasSuffix(filePath, ".graphql"), strings.HasSuffix(filePath, ".graphqls"), strings.HasSuffix(filePath, ".gql"):
		return "graphql"
	}
	return ""
}

func filterFileNodes(filePath string, nodes []*basetypes.Node) []*basetypes.Node {
	var result []*basetypes.Node
	for _, n := range nodes {
		if n != nil && n.FilePath == filePath {
			result = append(result, n)
		}
	}
	return result
}

func findEnclosingSymbol(nodes []*basetypes.Node, line int) string {
	var best *basetypes.Node
	for _, n := range nodes {
		if n != nil && n.StartLine <= line && n.EndLine >= line {
			if best == nil || (n.EndLine-n.StartLine) < (best.EndLine-best.StartLine) {
				best = n
			}
		}
	}
	if best == nil {
		return ""
	}
	if best.QualName != "" {
		return best.QualName
	}
	return best.ID
}

func lineAtOffset(lines []string, offset int) int {
	pos := 0
	for i, l := range lines {
		pos += len(l) + 1
		if pos > offset {
			return i + 1
		}
	}
	return len(lines)
}

// Ensure unused imports are referenced
var _ = sort.Slice
