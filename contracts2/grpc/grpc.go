// Package grpc 提供 gRPC RPC 服务契约提取功能。
package grpc

import (
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// GRPCExtractor 检测 gRPC 服务定义（提供方）和客户端调用（消费方）。
type GRPCExtractor struct{}

var _ contracts2.Extractor = (*GRPCExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *GRPCExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python", "java", "kotlin", "protobuf"}
}

// Extract 扫描源码中的 gRPC 模式并返回契约。
func (e *GRPCExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	lang := detectLanguage(filePath)
	var out []contracts2.Contract

	if strings.HasSuffix(filePath, ".proto") {
		out = append(out, e.extractProtoProviders(filePath, src)...)
	}

	out = append(out, e.extractServerRegistrations(lang, filePath, src, nodes)...)
	out = append(out, e.extractConsumers(lang, filePath, src, nodes)...)

	return out
}

// extractProtoProviders 从 .proto 文件提取服务定义。
func (e *GRPCExtractor) extractProtoProviders(filePath string, src []byte) []contracts2.Contract {
	var out []contracts2.Contract
	text := string(src)

	// 解析 service 块
	serviceRe := regexp.MustCompile(`service\s+(\w+)\s*\{`)
	rpcRe := regexp.MustCompile(`rpc\s+(\w+)\s*\(\s*(?:stream\s+)?(\w+)\s*\)\s+returns\s+\(\s*(?:stream\s+)?(\w+)\s*\)`)

	services := serviceRe.FindAllStringSubmatchIndex(text, -1)
	for _, svcMatch := range services {
		serviceName := text[svcMatch[2]:svcMatch[3]]

		// 查找该 service 内的所有 rpc
		for _, rpcMatch := range rpcRe.FindAllStringSubmatchIndex(text, -1) {
			methodName := text[rpcMatch[2]:rpcMatch[3]]
			contractID := contracts2.MakeContractID(contracts2.ContractGRPC, methodName, methodName, serviceName, "")

			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractGRPC,
				Role:      contracts2.RoleProvider,
				FilePath:  filePath,
				Meta:      map[string]any{"service": serviceName, "method": methodName},
				Confidence: 0.95,
			})
		}
	}

	return out
}

// extractServerRegistrations 提取 Go 服务端注册调用。
func (e *GRPCExtractor) extractServerRegistrations(lang, filePath string, src []byte, nodes []*basetypes.Node) []contracts2.Contract {
	if lang != "go" {
		return nil
	}

	var out []contracts2.Contract
	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes := filterFileNodes(filePath, nodes)
	sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

	// 检测 Register<service>Server 调用
	regRe := regexp.MustCompile(`Register(\w+)Server\s*\(`)
	for _, m := range regRe.FindAllStringIndex(text, -1) {
		serviceName := text[m[2]:m[3]]
		lineNum := lineAtOffset(lines, m[0])
		symbolID := findEnclosingSymbol(fileNodes, lineNum)

		contractID := contracts2.MakeContractID(contracts2.ContractGRPC, serviceName, "Register", serviceName, "")
		out = append(out, contracts2.Contract{
			ID:        contractID,
			Type:      contracts2.ContractGRPC,
			Role:      contracts2.RoleProvider,
			SymbolID:  symbolID,
			FilePath:  filePath,
			Line:      lineNum,
			Meta:      map[string]any{"service": serviceName, "kind": "registration"},
			Confidence: 0.85,
		})
	}

	return out
}

// extractConsumers 提取 gRPC 客户端调用。
func (e *GRPCExtractor) extractConsumers(lang, filePath string, src []byte, nodes []*basetypes.Node) []contracts2.Contract {
	var out []contracts2.Contract
	text := string(src)
	lines := strings.Split(text, "\n")

	// Go: client.Method( 模式
	if lang == "go" {
		fileNodes := filterFileNodes(filePath, nodes)
		sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

		callRe := regexp.MustCompile(`(\w+)\.(\w+)\(\s*(?:ctx|in)`)
		for _, m := range callRe.FindAllStringSubmatchIndex(text, -1) {
			serviceName := text[m[2]:m[3]]
			methodName := text[m[4]:m[5]]

			// 过滤掉非 gRPC 的调用
			if !isGrpcClientCall(serviceName, text, m[0]) {
				continue
			}

			lineNum := lineAtOffset(lines, m[0])
			symbolID := findEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts2.MakeContractID(contracts2.ContractGRPC, methodName, methodName, serviceName, "")
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractGRPC,
				Role:      contracts2.RoleConsumer,
				SymbolID:  symbolID,
				FilePath:  filePath,
				Line:      lineNum,
				Meta:      map[string]any{"service": serviceName, "method": methodName},
				Confidence: 0.8,
			})
		}
		return out
	}

	// TypeScript: client.method( 模式 (grpc-web / @grpc/grpc-js)
	if lang == "typescript" || lang == "javascript" {
		fileNodes := filterFileNodes(filePath, nodes)
		sort.Slice(fileNodes, func(i, j int) bool { return fileNodes[i].StartLine < fileNodes[j].StartLine })

		// client.request(new Request()) 或 client.method(request)
		tsRe := regexp.MustCompile(`(\w+)\s*\.\s*(\w+)\s*\(\s*(?:new\s+\w+Request|request)`)
		for _, m := range tsRe.FindAllStringSubmatchIndex(text, -1) {
			serviceName := text[m[2]:m[3]]
			methodName := text[m[4]:m[5]]

			if !isTsGrpcCall(serviceName, text, m[0]) {
				continue
			}

			lineNum := lineAtOffset(lines, m[0])
			symbolID := findEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts2.MakeContractID(contracts2.ContractGRPC, methodName, methodName, serviceName, "")
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractGRPC,
				Role:      contracts2.RoleConsumer,
				SymbolID:  symbolID,
				FilePath:  filePath,
				Line:      lineNum,
				Meta:      map[string]any{"service": serviceName, "method": methodName},
				Confidence: 0.75,
			})
		}
	}

	// Python: stub.method(request) 模式（gRPC stub 方法调用）
	if lang == "python" {
		fileNodes := filterFileNodes(filePath, nodes)

		pyRe := regexp.MustCompile(`(\w+)\s*\.\s*(\w+)\s*\(\s*(?:request|in_)`)
		for _, m := range pyRe.FindAllStringSubmatchIndex(text, -1) {
			serviceName := text[m[2]:m[3]]
			methodName := text[m[4]:m[5]]

			if !isPythonGrpcCall(serviceName, text, m[0]) {
				continue
			}

			lineNum := lineAtOffset(lines, m[0])
			symbolID := findEnclosingSymbol(fileNodes, lineNum)

			contractID := contracts2.MakeContractID(contracts2.ContractGRPC, methodName, methodName, serviceName, "")
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractGRPC,
				Role:      contracts2.RoleConsumer,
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

// --- 辅助函数 ---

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
	case strings.HasSuffix(filePath, ".proto"):
		return "protobuf"
	case strings.HasSuffix(filePath, ".ts"), strings.HasSuffix(filePath, ".tsx"):
		return "typescript"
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
