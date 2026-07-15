// Package grpc 鎻愪緵 gRPC RPC 鏈嶅姟濂戠害鎻愬彇鍔熻兘銆?
package codescan

import (
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	detect "github.com/winezer0/parser/langmeta/detect"
	"github.com/winezer0/parser/memstore"
)

// GRPCExtractor 鎻愬彇 gRPC 鏈嶅姟濂戠害銆?
type GRPCExtractor struct{}

var _ contracts3.Extractor = (*GRPCExtractor)(nil)

// SupportedLanguages 杩斿洖鏀寔鐨勮瑷€鍒楄〃銆?
func (e *GRPCExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python", "java", "kotlin", "protobuf"}
}

// Extract 鎵弿婧愮爜涓殑 gRPC 妯″紡骞惰繑鍥炲绾︺€?
func (e *GRPCExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	lang, _ := detect.DetectFile(filePath, src)
	var out []contracts3.Contract

	if strings.HasSuffix(filePath, ".proto") {
		out = append(out, e.extractProtoProviders(filePath, src)...)
	}

	out = append(out, e.extractServerRegistrations(lang, filePath, src, store)...)
	out = append(out, e.extractConsumers(lang, filePath, src, store)...)

	return out
}

// extractProtoProviders 浠?.proto 鏂囦欢鎻愬彇鏈嶅姟瀹氫箟銆?
func (e *GRPCExtractor) extractProtoProviders(filePath string, src []byte) []contracts3.Contract {
	var out []contracts3.Contract
	text := string(src)

	// 瑙ｆ瀽 service 鍧?
	serviceRe := regexp.MustCompile(`service\s+(\w+)\s*\{`)
	rpcRe := regexp.MustCompile(`rpc\s+(\w+)\s*\(\s*(?:stream\s+)?(\w+)\s*\)\s+returns\s+\(\s*(?:stream\s+)?(\w+)\s*\)`)

	services := serviceRe.FindAllStringSubmatchIndex(text, -1)
	for _, svcMatch := range services {
		serviceName := text[svcMatch[2]:svcMatch[3]]

		// 鏌ユ壘璇?service 鍐呯殑鎵€鏈?rpc
		for _, rpcMatch := range rpcRe.FindAllStringSubmatchIndex(text, -1) {
			methodName := text[rpcMatch[2]:rpcMatch[3]]
			contractID := contracts3.MakeContractID(contracts3.ContractGRPC, methodName, methodName, serviceName, "")

			out = append(out, contracts3.Contract{
				ID:        contractID,
				Type:      contracts3.ContractGRPC,
				Role:      contracts3.RoleProvider,
				FilePath:  filePath,
				Meta:      map[string]any{"service": serviceName, "method": methodName},
				Confidence: 0.95,
			})
		}
	}

	return out
}

// extractServerRegistrations 鎻愬彇 Go 鏈嶅姟绔敞鍐岃皟鐢ㄣ€?
func (e *GRPCExtractor) extractServerRegistrations(lang, filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	if lang != "go" {
		return nil
	}

	var out []contracts3.Contract
	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes := store.GetFileNodes(filePath)
	sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

	// 鍖归厤 Register<service>Server 璋冪敤涓ょ椋庢牸
	regRe := regexp.MustCompile(`Register(\w+)Server\s*\(`)
	for _, m := range regRe.FindAllStringIndex(text, -1) {
		serviceName := text[m[2]:m[3]]
		lineNum := contracts3.LineAtOffset(lines, m[0])
		symbolID := contracts3.FindEnclosingSymbol(fileNodes, lineNum)

		contractID := contracts3.MakeContractID(contracts3.ContractGRPC, serviceName, "Register", serviceName, "")
		out = append(out, contracts3.Contract{
			ID:        contractID,
			Type:      contracts3.ContractGRPC,
			Role:      contracts3.RoleProvider,
			SymbolID:  symbolID,
			FilePath:  filePath,
			Line:      lineNum,
			Meta:      map[string]any{"service": serviceName, "kind": "registration"},
			Confidence: 0.85,
		})
	}

	return out
}

// extractConsumers 鎻愬彇 gRPC 瀹㈡埛绔皟鐢ㄣ€?
func (e *GRPCExtractor) extractConsumers(lang, filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	var out []contracts3.Contract
	text := string(src)
	lines := strings.Split(text, "\n")

	// Go: client.Method( 妯″紡
	if lang == "go" {
		fileNodes := store.GetFileNodes(filePath)
		sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

		callRe := regexp.MustCompile(`(\w+)\.(\w+)\(\s*(?:ctx|in)`)
		for _, m := range callRe.FindAllStringSubmatchIndex(text, -1) {
			serviceName := text[m[2]:m[3]]
			methodName := text[m[4]:m[5]]

			// 杩囨护鎺夐潪 gRPC 鐨勮皟鐢?
			if !isGrpcClientCall(serviceName, text, m[0]) {
				continue
			}

			lineNum := contracts3.LineAtOffset(lines, m[0])
			symbolID := contracts3.FindEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts3.MakeContractID(contracts3.ContractGRPC, methodName, methodName, serviceName, "")
			out = append(out, contracts3.Contract{
				ID:        contractID,
				Type:      contracts3.ContractGRPC,
				Role:      contracts3.RoleConsumer,
				SymbolID:  symbolID,
				FilePath:  filePath,
				Line:      lineNum,
				Meta:      map[string]any{"service": serviceName, "method": methodName},
				Confidence: 0.8,
			})
		}
		return out
	}

	// TypeScript: client.method( 妯″紡 (grpc-web / @grpc/grpc-js)
	if lang == "typescript" || lang == "javascript" {
		fileNodes := store.GetFileNodes(filePath)
		sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

		// client.request(new Request()) 鎴?client.method(request)
		tsRe := regexp.MustCompile(`(\w+)\s*\.\s*(\w+)\s*\(\s*(?:new\s+\w+Request|request)`)
		for _, m := range tsRe.FindAllStringSubmatchIndex(text, -1) {
			serviceName := text[m[2]:m[3]]
			methodName := text[m[4]:m[5]]

			if !isTsGrpcCall(serviceName, text, m[0]) {
				continue
			}

			lineNum := contracts3.LineAtOffset(lines, m[0])
			symbolID := contracts3.FindEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts3.MakeContractID(contracts3.ContractGRPC, methodName, methodName, serviceName, "")
			out = append(out, contracts3.Contract{
				ID:        contractID,
				Type:      contracts3.ContractGRPC,
				Role:      contracts3.RoleConsumer,
				SymbolID:  symbolID,
				FilePath:  filePath,
				Line:      lineNum,
				Meta:      map[string]any{"service": serviceName, "method": methodName},
				Confidence: 0.75,
			})
		}
	}

	// Python: stub.method(request) 妯″紡锛坓RPC stub 鏂规硶璋冪敤锛?
	if lang == "python" {
		fileNodes := store.GetFileNodes(filePath)

		pyRe := regexp.MustCompile(`(\w+)\s*\.\s*(\w+)\s*\(\s*(?:request|in_)`)
		for _, m := range pyRe.FindAllStringSubmatchIndex(text, -1) {
			serviceName := text[m[2]:m[3]]
			methodName := text[m[4]:m[5]]

			if !isPythonGrpcCall(serviceName, text, m[0]) {
				continue
			}

			lineNum := contracts3.LineAtOffset(lines, m[0])
			symbolID := contracts3.FindEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts3.MakeContractID(contracts3.ContractGRPC, methodName, methodName, serviceName, "")
			out = append(out, contracts3.Contract{
				ID:        contractID,
				Type:      contracts3.ContractGRPC,
				Role:      contracts3.RoleConsumer,
				SymbolID:  symbolID,
				FilePath:  filePath,
				Line:      lineNum,
				Meta:      map[string]any{"service": serviceName, "method": methodName},
				Confidence: 0.7,
			})
		}
	}

	return out
}

func isGrpcClientCall(serviceName string, text string, offset int) bool {
	prefix := text[max(0, offset-50):offset]
	return strings.Contains(prefix, "New") || strings.Contains(prefix, "Client")
}

func isTsGrpcCall(serviceName string, text string, offset int) bool {
	prefix := text[max(0, offset-60):offset]
	return strings.Contains(prefix, "client") || strings.Contains(prefix, "Client") ||
		strings.Contains(prefix, "grpc") || strings.Contains(prefix, "proto")
}

func isPythonGrpcCall(serviceName string, text string, offset int) bool {
	prefix := text[max(0, offset-60):offset]
	return strings.Contains(prefix, "stub") || strings.Contains(prefix, "Stub") ||
		strings.Contains(prefix, "grpc") || strings.Contains(prefix, "channel")
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func init() {
	contracts3.RegisterExtractor(&GRPCExtractor{})
}

