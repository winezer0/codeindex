// Package graphql 鎻愪緵 GraphQL 鏌ヨ鎺ュ彛濂戠害鎻愬彇鍔熻兘銆?
package codescan

import (
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	detect "github.com/winezer0/parser/langmeta/detect"
	"github.com/winezer0/parser/memstore"
)

// GraphQLExtractor 妫€娴?GraphQL schema 瀹氫箟鍜屾煡璇㈡搷浣溿€?
type GraphQLExtractor struct{}

var _ contracts3.Extractor = (*GraphQLExtractor)(nil)

// SupportedLanguages 杩斿洖鏀寔鐨勮瑷€鍒楄〃銆?
func (e *GraphQLExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python", "java", "kotlin"}
}

// Extract 鎵弿婧愮爜涓殑 GraphQL 妯″紡骞惰繑鍥炲绾︺€?
func (e *GraphQLExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	lang, _ := detect.DetectFile(filePath, src)
	if lang == "" {
		return nil
	}

	var out []contracts3.Contract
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

			contractID := contracts3.MakeContractID(contracts3.ContractGraphQL, fieldName, fieldName, typeName, "")
			out = append(out, contracts3.Contract{
				ID:        contractID,
				Type:      contracts3.ContractGraphQL,
				Role:      contracts3.RoleProvider,
				FilePath:  filePath,
				Meta:      map[string]any{"type": typeName, "field": fieldName},
				Confidence: 0.9,
			})
		}
	}

	// GraphQL query/mutation 娑堣垂鏂?
	if lang == "go" || lang == "typescript" || lang == "javascript" {
		queryRe := regexp.MustCompile(`(?:query|mutation|subscription)\s+(\w+)`)
		for _, m := range queryRe.FindAllStringSubmatchIndex(text, -1) {
			opName := text[m[2]:m[3]]
			lineNum := contracts3.LineAtOffset(lines, m[0])
			symbolID := contracts3.FindEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts3.MakeContractID(contracts3.ContractGraphQL, opName, opName, "", "")
			out = append(out, contracts3.Contract{
				ID:        contractID,
				Type:      contracts3.ContractGraphQL,
				Role:      contracts3.RoleConsumer,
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




func init() {
	contracts3.RegisterExtractor(&GraphQLExtractor{})
}