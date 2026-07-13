// Package thrift 提供 Apache Thrift 服务契约提取功能。
package thrift

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// ThriftExtractor 检测 Thrift 服务定义和调用。
type ThriftExtractor struct{}

var _ contracts2.Extractor = (*ThriftExtractor)(nil)

func (e *ThriftExtractor) SupportedLanguages() []string { return []string{"thrift", "go", "python", "java"} }

// clientRe 检测 New<Service>Client 调用模式。
var clientRe = regexp.MustCompile(`New(\w+)Client\s*\(`)

func (e *ThriftExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	var out []contracts2.Contract
	text := string(src)

	if strings.HasSuffix(filePath, ".thrift") {
		svcRe := regexp.MustCompile(`service\s+(\w+)(?:\s+extends\s+([\w.]+))?\s*\{`)
		rpcRe := regexp.MustCompile(`(?m)^\s*(?:oneway\s+)?[\w.]+\s+(\w+)\s*\(`)
		for _, svc := range svcRe.FindAllStringSubmatchIndex(text, -1) {
			svcName := text[svc[2]:svc[3]]
			for _, rpc := range rpcRe.FindAllStringSubmatchIndex(text, -1) {
				methodName := text[rpc[2]:rpc[3]]
				contractID := contracts2.MakeContractID(contracts2.ContractThrift, methodName, methodName, svcName, "")
				out = append(out, contracts2.Contract{
					ID: contractID, Type: contracts2.ContractThrift, Role: contracts2.RoleProvider,
					FilePath: filePath, Meta: map[string]any{"service": svcName, "method": methodName},
					Confidence: 0.9,
				})
			}
		}
	}

	out = append(out, e.extractConsumers(filePath, src)...)
	return out
}

// extractConsumers 扫描源码中的 New<Service>Client 调用并生成 consumer 契约。
func (e *ThriftExtractor) extractConsumers(filePath string, src []byte) []contracts2.Contract {
	ext := strings.ToLower(filePath)
	if !strings.HasSuffix(ext, ".go") && !strings.HasSuffix(ext, ".py") &&
		!strings.HasSuffix(ext, ".java") && !strings.HasSuffix(ext, ".ts") &&
		!strings.HasSuffix(ext, ".js") {
		return nil
	}

	var out []contracts2.Contract
	text := string(src)
	lines := strings.Split(text, "\n")

	for _, m := range clientRe.FindAllStringSubmatchIndex(text, -1) {
		svcName := text[m[2]:m[3]]
		lineNum := lineAtOffset(lines, m[0])
		contractID := contracts2.MakeContractID(contracts2.ContractThrift, svcName, "", svcName, "")
		out = append(out, contracts2.Contract{
			ID:         contractID,
			Type:       contracts2.ContractThrift,
			Role:       contracts2.RoleConsumer,
			FilePath:   filePath,
			Line:       lineNum,
			Meta:       map[string]any{"service": svcName, "kind": "client"},
			Confidence: 0.85,
		})
	}
	return out
}

// lineAtOffset 根据字节偏移量计算行号 (1-based)。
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
