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

// GRPCExtractor extracts gRPC service contracts.
type GRPCExtractor struct{}

// SupportedLanguages returns the list of supported languages.
func (e *GRPCExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python", "java", "kotlin", "protobuf"}
}

// Extract scans gRPC patterns in source code and returns contracts.
func (e *GRPCExtractor) Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	lang, _ := detect.DetectFile(filePath, src)
	if strings.HasSuffix(filePath, ".proto") {
		lang = "protobuf"
	}
	var out []contractmodel.Contract
	if lang == "protobuf" {
		out = append(out, extractProtoProviders(filePath, string(src))...)
	}
	out = append(out, e.extractServerRegistrations(ctx, lang, filePath, src, store)...)
	out = append(out, extractNestGRPCProviders(ctx, lang, filePath, src, store)...)
	out = append(out, e.extractConsumers(ctx, lang, filePath, src, store)...)
	return out
}

var nestGRPCMethodRe = regexp.MustCompile(`(?ms)@Grpc(?:Stream)?Method\s*\(\s*["']([^"']+)["'](?:\s*,\s*["']([^"']+)["'])?[^)]*\)\s*(?:public\s+|private\s+|protected\s+|static\s+|async\s+)*([A-Za-z_$]\w*)\s*\(`)

// extractNestGRPCProviders extracts NestJS code-first gRPC method decorators.
func extractNestGRPCProviders(ctx context.Context, lang, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	if lang != "typescript" && lang != "javascript" {
		return nil
	}
	text := string(src)
	if !strings.Contains(text, "@nestjs/microservices") {
		return nil
	}
	lines := strings.Split(text, "\n")
	if ctx == nil {
		ctx = context.Background()
	}
	fileNodes, err := sortedFileNodes(ctx, store, filePath)
	if err != nil {
		return nil
	}
	var out []contractmodel.Contract
	for _, match := range nestGRPCMethodRe.FindAllStringSubmatchIndex(text, -1) {
		service := text[match[2]:match[3]]
		method := ""
		if match[4] >= 0 {
			method = text[match[4]:match[5]]
		}
		handler := text[match[6]:match[7]]
		if method == "" {
			method = handler
		}
		line := contractmodel.LineAtOffset(lines, match[0])
		contractID := contractmodel.MakeContractID(contractmodel.ContractGRPC, method, method, service, "")
		meta := map[string]any{
			basetypes.MetaService:       service,
			basetypes.MetaMethod:        method,
			basetypes.MetaTransport:     "grpc",
			basetypes.MetaFramework:     basetypes.FrameworkNestJS,
			basetypes.MetaRouteHandlers: []string{handler},
		}
		out = append(out, contractmodel.Contract{
			ID: contractID, Type: contractmodel.ContractGRPC, Role: contractmodel.RoleProvider,
			SymbolID: contractmodel.FindEnclosingSymbol(fileNodes, line), FilePath: filePath,
			Line: line, Meta: meta, Origin: basetypes.OriginTextMatched,
		})
	}
	return out
}

type protoServiceSpec struct {
	name string
	body string
}

func extractProtoProviders(filePath, text string) []contractmodel.Contract {
	var out []contractmodel.Contract
	for _, service := range parseProtoServices(text) {
		for _, methodName := range parseProtoMethods(service.body) {
			contractID := contractmodel.MakeContractID(contractmodel.ContractGRPC, methodName, methodName, service.name, "")
			out = append(out, contractmodel.Contract{
				ID:       contractID,
				Type:     contractmodel.ContractGRPC,
				Role:     contractmodel.RoleProvider,
				FilePath: filePath,
				Meta:     map[string]any{basetypes.MetaService: service.name, basetypes.MetaMethod: methodName},
				Origin:   basetypes.OriginTextMatched,
			})
		}
	}
	return out
}
func parseProtoServices(text string) []protoServiceSpec {
	serviceRe := regexp.MustCompile(`service\s+(\w+)\s*\{`)
	var services []protoServiceSpec
	for _, m := range serviceRe.FindAllStringSubmatchIndex(text, -1) {
		name := text[m[2]:m[3]]
		bodyStart := m[1]
		bodyEnd := findClosingBrace(text, bodyStart-1)
		if bodyEnd <= bodyStart {
			continue
		}
		services = append(services, protoServiceSpec{name: name, body: text[bodyStart:bodyEnd]})
	}
	return services
}
func parseProtoMethods(body string) []string {
	rpcRe := regexp.MustCompile(`rpc\s+(\w+)\s*\(\s*(?:stream\s+)?\w+\s*\)\s+returns\s+\(\s*(?:stream\s+)?\w+\s*\)`)
	var methods []string
	for _, m := range rpcRe.FindAllStringSubmatchIndex(body, -1) {
		methods = append(methods, body[m[2]:m[3]])
	}
	return methods
}
func (e *GRPCExtractor) extractServerRegistrations(ctx context.Context, lang, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	if lang != "go" {
		return nil
	}
	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes, err := sortedFileNodes(ctx, store, filePath)
	if err != nil {
		return nil
	}
	regRe := regexp.MustCompile(`Register(\w+)Server\s*\(`)
	var out []contractmodel.Contract
	for _, m := range regRe.FindAllStringSubmatchIndex(text, -1) {
		serviceName := text[m[2]:m[3]]
		lineNum := contractmodel.LineAtOffset(lines, m[0])
		symbolID := contractmodel.FindEnclosingSymbol(fileNodes, lineNum)
		contractID := contractmodel.MakeContractID(contractmodel.ContractGRPC, serviceName, "Register", serviceName, "")
		out = append(out, contractmodel.Contract{
			ID:       contractID,
			Type:     contractmodel.ContractGRPC,
			Role:     contractmodel.RoleProvider,
			SymbolID: symbolID,
			FilePath: filePath,
			Line:     lineNum,
			Meta:     map[string]any{basetypes.MetaService: serviceName, basetypes.MetaKind: basetypes.SubKindRegistration},
			Origin:   basetypes.OriginTextMatched,
		})
	}
	return out
}
func (e *GRPCExtractor) extractConsumers(ctx context.Context, lang, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes, err := sortedFileNodes(ctx, store, filePath)
	if err != nil {
		return nil
	}
	switch lang {
	case "go":
		return grpcMethodConsumers(filePath, text, lines, fileNodes, grpcGoClientServices(text))
	case "typescript", "javascript":
		return grpcMethodConsumers(filePath, text, lines, fileNodes, grpcTSClientServices(text))
	case "python":
		return grpcMethodConsumers(filePath, text, lines, fileNodes, grpcPythonClientServices(text))
	default:
		return nil
	}
}
func grpcGoClientServices(text string) map[string]string {
	re := regexp.MustCompile(`(?m)(\w+)\s*(?::=|=)\s*(?:[\w.]+\.)?New(\w+)Client\s*\(`)
	services := rpcClientServices(text, re)
	mergeRPCClientServices(services, text, regexp.MustCompile(`(?m)var\s+(\w+)\s+(?:[\w.]+\.)?(\w+Client)\b`))
	return services
}
func grpcTSClientServices(text string) map[string]string {
	re := regexp.MustCompile(`(?m)(?:const|let|var)?\s*(\w+)\s*=\s*new\s+(\w+Client)\s*\(`)
	return rpcClientServices(text, re)
}
func grpcPythonClientServices(text string) map[string]string {
	re := regexp.MustCompile(`(?m)(\w+)\s*=\s*(?:[\w.]+_grpc\.)?(\w+Stub)\s*\(`)
	return rpcClientServices(text, re)
}
func rpcClientServices(text string, re *regexp.Regexp) map[string]string {
	services := make(map[string]string)
	mergeRPCClientServices(services, text, re)
	return services
}
func mergeRPCClientServices(services map[string]string, text string, re *regexp.Regexp) {
	for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
		services[text[m[2]:m[3]]] = normalizeClientService(text[m[4]:m[5]])
	}
}
func grpcMethodConsumers(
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
		if !ok {
			serviceName, ok = inferGrpcServiceFromReceiver(receiver, text, m[0])
		}
		if !ok || methodName == "" {
			continue
		}
		lineNum := contractmodel.LineAtOffset(lines, m[0])
		symbolID := contractmodel.FindEnclosingSymbol(fileNodes, lineNum)
		key := serviceName + "." + methodName + "." + symbolID
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		contractID := contractmodel.MakeContractID(contractmodel.ContractGRPC, methodName, methodName, serviceName, "")
		out = append(out, contractmodel.Contract{
			ID:       contractID,
			Type:     contractmodel.ContractGRPC,
			Role:     contractmodel.RoleConsumer,
			SymbolID: symbolID,
			FilePath: filePath,
			Line:     lineNum,
			Meta:     map[string]any{basetypes.MetaService: serviceName, basetypes.MetaMethod: methodName},
			Origin:   basetypes.OriginTextMatched,
		})
	}
	return out
}
func inferGrpcServiceFromReceiver(receiver, text string, offset int) (string, bool) {
	if !isGrpcClientCall(receiver, text, offset) {
		return "", false
	}
	service := normalizeClientService(receiver)
	if service == receiver {
		return "", false
	}
	if !startsWithUpper(service) {
		return "", false
	}
	return service, true
}
func startsWithUpper(value string) bool {
	return value != "" && value[0] >= 'A' && value[0] <= 'Z'
}
func isGrpcClientCall(serviceName string, text string, offset int) bool {
	prefix := text[max(0, offset-60):offset]
	return strings.Contains(prefix, "New") || strings.Contains(prefix, "Client") ||
		strings.Contains(prefix, "Stub") || strings.Contains(prefix, "grpc") ||
		strings.Contains(prefix, "proto")
}
func sortedFileNodes(ctx context.Context, store memstore.ContextStore, filePath string) ([]*basetypes.Node, error) {
	fileNodes, err := store.GetFileNodesContext(ctx, filePath)
	if err != nil {
		return nil, err
	}
	sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })
	return fileNodes, nil
}
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
