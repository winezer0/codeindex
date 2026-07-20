// Package graphql 提供 GraphQL 查询接口契约提取功能。
package codescan

import (
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
	detect "github.com/winezer0/parser/langmeta/detect"
	"github.com/winezer0/parser/memstore"
)

// GraphQLExtractor 检测 GraphQL schema 定义和查询操作。
type GraphQLExtractor struct{}

var _ model.Extractor = (*GraphQLExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *GraphQLExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python", "java", "kotlin"}
}

// Extract 扫描源码中的 GraphQL 模式并返回契约。
func (e *GraphQLExtractor) Extract(filePath string, src []byte, store memstore.Store) []model.Contract {
	lang, _ := detect.DetectFile(filePath, src)
	if lang == "" {
		return nil
	}

	var out []model.Contract
	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes := store.GetFileNodes(filePath)
	sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

	// GraphQL schema definition
	schemaRe := regexp.MustCompile(`(?s)type\s+(Query|Mutation|Subscription)\s*\{([^}]*)\}`)
	typeRe := regexp.MustCompile(`(?m)^\s+(\w+)\s*[\(:]`)

	for _, schemaMatch := range schemaRe.FindAllStringSubmatchIndex(text, -1) {
		typeName := text[schemaMatch[2]:schemaMatch[3]]
		body := text[schemaMatch[4]:schemaMatch[5]]

		for _, fieldMatch := range typeRe.FindAllStringSubmatchIndex(body, -1) {
			fieldName := body[fieldMatch[2]:fieldMatch[3]]

			contractID := model.MakeContractID(model.ContractGraphQL, fieldName, fieldName, typeName, "")
			out = append(out, model.Contract{
				ID:         contractID,
				Type:       model.ContractGraphQL,
				Role:       model.RoleProvider,
				FilePath:   filePath,
				Meta:       map[string]any{basetypes.MetaType: typeName, basetypes.MetaField: fieldName},
				Confidence: 0.9,
			})
		}
	}

	// GraphQL query/mutation 娑堣垂鏂?
	if lang == "go" || lang == "typescript" || lang == "javascript" {
		queryRe := regexp.MustCompile(`(?:query|mutation|subscription)\s+(\w+)`)
		for _, m := range queryRe.FindAllStringSubmatchIndex(text, -1) {
			opName := text[m[2]:m[3]]
			lineNum := model.LineAtOffset(lines, m[0])
			symbolID := model.FindEnclosingSymbol(fileNodes, lineNum)

			contractID := model.MakeContractID(model.ContractGraphQL, opName, opName, "", "")
			out = append(out, model.Contract{
				ID:         contractID,
				Type:       model.ContractGraphQL,
				Role:       model.RoleConsumer,
				SymbolID:   symbolID,
				FilePath:   filePath,
				Line:       lineNum,
				Meta:       map[string]any{basetypes.MetaOperation: opName},
				Confidence: 0.7,
			})
		}
	}

	return out
}
