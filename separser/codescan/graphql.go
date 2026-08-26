// Package codescan provides source code supplementary contract scanners.
package codescan

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	detect "github.com/winezer0/parser/langmeta/detect"
	"github.com/winezer0/parser/memstore"
)

// GraphQLExtractor detects GraphQL schema definitions and query operations.
type GraphQLExtractor struct{}

// SupportedLanguages returns the list of supported languages.
func (e *GraphQLExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python", "java", "kotlin", "graphql"}
}

// Extract scans GraphQL patterns in source code and returns contracts.
func (e *GraphQLExtractor) Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	lang, _ := detect.DetectFile(filePath, src)
	if strings.HasSuffix(filePath, ".graphql") || strings.HasSuffix(filePath, ".gql") {
		lang = "graphql"
	}
	if lang == "" {
		return nil
	}

	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes, err := store.GetFileNodesContext(ctx, filePath)
	if err != nil {
		return nil
	}
	sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

	out := extractGraphQLProviders(filePath, text)
	if lang == "go" || lang == "typescript" || lang == "javascript" {
		out = append(out, extractGraphQLConsumers(filePath, text, lines, fileNodes)...)
	}
	return out
}

func extractGraphQLProviders(filePath, text string) []contractmodel.Contract {
	schemaRe := regexp.MustCompile(`(?s)type\s+(Query|Mutation|Subscription)\s*\{([^}]*)\}`)
	fieldRe := regexp.MustCompile(`(?m)^\s+(\w+)\s*[\(:]`)

	var out []contractmodel.Contract
	for _, schemaMatch := range schemaRe.FindAllStringSubmatchIndex(text, -1) {
		typeName := text[schemaMatch[2]:schemaMatch[3]]
		body := text[schemaMatch[4]:schemaMatch[5]]
		for _, fieldMatch := range fieldRe.FindAllStringSubmatchIndex(body, -1) {
			fieldName := body[fieldMatch[2]:fieldMatch[3]]
			contractID := contractmodel.MakeContractID(contractmodel.ContractGraphQL, fieldName, fieldName, typeName, "")
			out = append(out, contractmodel.Contract{
				ID:         contractID,
				Type:       contractmodel.ContractGraphQL,
				Role:       contractmodel.RoleProvider,
				FilePath:   filePath,
				Meta:       map[string]any{basetypes.MetaType: typeName, basetypes.MetaField: fieldName},
				Origin:      basetypes.OriginTextMatched,
			})
		}
	}
	return out
}

func extractGraphQLConsumers(filePath, text string, lines []string, fileNodes []*basetypes.Node) []contractmodel.Contract {
	queryRe := regexp.MustCompile(`(?s)\b(query|mutation|subscription)\s+(\w+)[^{]*\{([^}]*)\}`)

	var out []contractmodel.Contract
	for _, m := range queryRe.FindAllStringSubmatchIndex(text, -1) {
		opKind := normalizeGraphQLOperation(text[m[2]:m[3]])
		opName := text[m[4]:m[5]]
		fields := selectedGraphQLFields(text[m[6]:m[7]])
		if len(fields) == 0 {
			fields = []string{opName}
		}

		lineNum := contractmodel.LineAtOffset(lines, m[0])
		symbolID := contractmodel.FindEnclosingSymbol(fileNodes, lineNum)
		for _, fieldName := range fields {
			contractID := contractmodel.MakeContractID(contractmodel.ContractGraphQL, fieldName, fieldName, opKind, "")
			out = append(out, contractmodel.Contract{
				ID:         contractID,
				Type:       contractmodel.ContractGraphQL,
				Role:       contractmodel.RoleConsumer,
				SymbolID:   symbolID,
				FilePath:   filePath,
				Line:       lineNum,
				Meta:       map[string]any{basetypes.MetaOperation: opName, basetypes.MetaType: opKind, basetypes.MetaField: fieldName},
				Origin:      basetypes.OriginTextMatched,
			})
		}
	}
	return out
}

func normalizeGraphQLOperation(op string) string {
	switch strings.ToLower(op) {
	case "mutation":
		return "Mutation"
	case "subscription":
		return "Subscription"
	default:
		return "Query"
	}
}

func selectedGraphQLFields(body string) []string {
	var fields []string
	depth := 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '{':
			depth++
			continue
		case '}':
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth != 0 || !isGraphQLIdentStart(body[i]) {
			continue
		}
		name, next := readGraphQLIdent(body, i)
		fieldName, end := resolveGraphQLAlias(body, name, next)
		fields = append(fields, fieldName)
		i = skipGraphQLSelection(body, end)
	}
	return fields
}

func resolveGraphQLAlias(body, name string, offset int) (string, int) {
	next := skipGraphQLSpaces(body, offset)
	if next >= len(body) || body[next] != ':' {
		return name, offset
	}
	next = skipGraphQLSpaces(body, next+1)
	if next >= len(body) || !isGraphQLIdentStart(body[next]) {
		return name, offset
	}
	return readGraphQLIdent(body, next)
}

func readGraphQLIdent(s string, offset int) (string, int) {
	end := offset + 1
	for end < len(s) && isGraphQLIdentPart(s[end]) {
		end++
	}
	return s[offset:end], end
}

func skipGraphQLSelection(s string, offset int) int {
	i := skipGraphQLSpaces(s, offset)
	if i < len(s) && s[i] == '(' {
		i = skipBalancedGraphQL(s, i, '(', ')')
	}
	i = skipGraphQLSpaces(s, i)
	if i < len(s) && s[i] == '{' {
		i = skipBalancedGraphQL(s, i, '{', '}')
	}
	return i
}

func skipBalancedGraphQL(s string, offset int, open, close byte) int {
	depth := 0
	for i := offset; i < len(s); i++ {
		if s[i] == open {
			depth++
		}
		if s[i] == close {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(s) - 1
}

func skipGraphQLSpaces(s string, offset int) int {
	for offset < len(s) && (s[offset] == ' ' || s[offset] == '\t' || s[offset] == '\n' || s[offset] == '\r') {
		offset++
	}
	return offset
}

func isGraphQLIdentStart(ch byte) bool {
	return ch == '_' || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')
}

func isGraphQLIdentPart(ch byte) bool {
	return isGraphQLIdentStart(ch) || (ch >= '0' && ch <= '9')
}
