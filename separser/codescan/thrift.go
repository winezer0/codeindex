// Package codescan provides source code supplementary contract scanners.
package codescan

import (
	"context"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// ThriftExtractor detects Thrift service definitions and calls.
type ThriftExtractor struct{}

// SupportedLanguages returns the list of supported languages.
func (e *ThriftExtractor) SupportedLanguages() []string {
	return []string{"thrift", "go", "python", "java", "typescript", "javascript"}
}

// Extract scans Thrift patterns in source code and returns contracts.
func (e *ThriftExtractor) Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	var out []contractmodel.Contract
	text := string(src)
	if strings.HasSuffix(filePath, ".thrift") {
		out = append(out, extractThriftProviders(filePath, text)...)
	}
	out = append(out, e.extractConsumers(ctx, filePath, text, store)...)
	return out
}

type thriftServiceSpec struct {
	name string
	body string
}

func extractThriftProviders(filePath, text string) []contractmodel.Contract {
	var out []contractmodel.Contract
	for _, service := range parseThriftServices(text) {
		for _, methodName := range parseThriftMethods(service.body) {
			contractID := contractmodel.MakeContractID(contractmodel.ContractThrift, methodName, methodName, service.name, "")
			out = append(out, contractmodel.Contract{
				ID:         contractID,
				Type:       contractmodel.ContractThrift,
				Role:       contractmodel.RoleProvider,
				FilePath:   filePath,
				Meta:       map[string]any{basetypes.MetaService: service.name, basetypes.MetaMethod: methodName},
				Origin:      basetypes.OriginTextMatched,
			})
		}
	}
	return out
}

func parseThriftServices(text string) []thriftServiceSpec {
	serviceRe := regexp.MustCompile(`service\s+(\w+)(?:\s+extends\s+[\w.]+)?\s*\{`)
	var services []thriftServiceSpec
	for _, m := range serviceRe.FindAllStringSubmatchIndex(text, -1) {
		name := text[m[2]:m[3]]
		bodyStart := m[1]
		bodyEnd := findClosingBrace(text, bodyStart-1)
		if bodyEnd <= bodyStart {
			continue
		}
		services = append(services, thriftServiceSpec{name: name, body: text[bodyStart:bodyEnd]})
	}
	return services
}

func parseThriftMethods(body string) []string {
	methodRe := regexp.MustCompile(`(?m)^\s*(?:oneway\s+)?[\w.<>]+\s+(\w+)\s*\(`)
	var methods []string
	for _, m := range methodRe.FindAllStringSubmatchIndex(body, -1) {
		methods = append(methods, body[m[2]:m[3]])
	}
	return methods
}

func findClosingBrace(text string, openOffset int) int {
	depth := 0
	for i := openOffset; i < len(text); i++ {
		if text[i] == '{' {
			depth++
		}
		if text[i] == '}' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func (e *ThriftExtractor) extractConsumers(ctx context.Context, filePath, text string, store memstore.ContextStore) []contractmodel.Contract {
	if !isThriftConsumerFile(filePath) || !hasThriftConsumerEvidence(text) {
		return nil
	}

	lines := strings.Split(text, "\n")
	fileNodes, err := store.GetFileNodesContext(ctx, filePath)
	if err != nil {
		return nil
	}
	clientServices := thriftClientServices(text)
	return thriftMethodConsumers(filePath, text, lines, fileNodes, clientServices)
}

// hasThriftConsumerEvidence excludes non-Thrift source code that only matches the generic Client construction shape.
func hasThriftConsumerEvidence(text string) bool {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "thrift") {
		return true
	}
	return thriftNestedClientRe.MatchString(text)
}

var thriftNestedClientRe = regexp.MustCompile(`\b\w+Service\.Client\s*\(`)

func isThriftConsumerFile(filePath string) bool {
	ext := strings.ToLower(filePath)
	return strings.HasSuffix(ext, ".go") || strings.HasSuffix(ext, ".py") ||
		strings.HasSuffix(ext, ".java") || strings.HasSuffix(ext, ".ts") ||
		strings.HasSuffix(ext, ".js")
}

func thriftClientServices(text string) map[string]string {
	services := make(map[string]string)
	for _, m := range thriftClientCtorRe.FindAllStringSubmatchIndex(text, -1) {
		varName := text[m[2]:m[3]]
		serviceName := normalizeClientService(text[m[4]:m[5]])
		services[varName] = serviceName
	}
	return services
}

var thriftClientCtorRe = regexp.MustCompile(`(?m)(\w+)\s*(?::=|=)\s*(?:new\s+)?(?:[\w.]+\.)?(?:New)?(\w+Client)\s*\(`)

func thriftMethodConsumers(
	filePath string,
	text string,
	lines []string,
	fileNodes []*basetypes.Node,
	clientServices map[string]string,
) []contractmodel.Contract {
	callRe := regexp.MustCompile(`(\w+)\s*\.\s*(\w+)\s*\(`)
	seen := make(map[string]struct{})
	var out []contractmodel.Contract
	for _, m := range callRe.FindAllStringSubmatchIndex(text, -1) {
		receiver := text[m[2]:m[3]]
		methodName := text[m[4]:m[5]]
		serviceName, ok := clientServices[receiver]
		if !ok || methodName == "" || methodName == "Close" {
			continue
		}
		lineNum := contractmodel.LineAtOffset(lines, m[0])
		symbolID := contractmodel.FindEnclosingSymbol(fileNodes, lineNum)
		key := serviceName + "." + methodName + "." + symbolID
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		contractID := contractmodel.MakeContractID(contractmodel.ContractThrift, methodName, methodName, serviceName, "")
		out = append(out, contractmodel.Contract{
			ID:         contractID,
			Type:       contractmodel.ContractThrift,
			Role:       contractmodel.RoleConsumer,
			SymbolID:   symbolID,
			FilePath:   filePath,
			Line:       lineNum,
			Meta:       map[string]any{basetypes.MetaService: serviceName, basetypes.MetaMethod: methodName},
			Origin:      basetypes.OriginTextMatched,
		})
	}
	return out
}
