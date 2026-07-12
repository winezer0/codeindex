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

func (e *ThriftExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	var out []contracts2.Contract
	text := string(src)

	if strings.HasSuffix(filePath, ".thrift") {
		svcRe := regexp.MustCompile(`service\s+(\w+)(?:\s+extends\s+([\w.]+))?\s*\{`)
		// 改进正则：支持 tab 缩进和返回类型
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

	return out
}
