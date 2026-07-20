// Package thrift 提供 Apache Thrift 服务契约提取功能。
package codescan

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// ThriftExtractor 检测 Thrift 服务定义和调用。
type ThriftExtractor struct{}

var _ model.Extractor = (*ThriftExtractor)(nil)

func (e *ThriftExtractor) SupportedLanguages() []string {
	return []string{"thrift", "go", "python", "java"}
}

// clientRe 检测 New<Service>Client 调用模式。
var clientRe = regexp.MustCompile(`New(\w+)Client\s*\(`)

func (e *ThriftExtractor) Extract(filePath string, src []byte, store memstore.Store) []model.Contract {
	var out []model.Contract
	text := string(src)

	if strings.HasSuffix(filePath, ".thrift") {
		svcRe := regexp.MustCompile(`service\s+(\w+)(?:\s+extends\s+([\w.]+))?\s*\{`)
		rpcRe := regexp.MustCompile(`(?m)^\s*(?:oneway\s+)?[\w.]+\s+(\w+)\s*\(`)
		for _, svc := range svcRe.FindAllStringSubmatchIndex(text, -1) {
			svcName := text[svc[2]:svc[3]]
			for _, rpc := range rpcRe.FindAllStringSubmatchIndex(text, -1) {
				methodName := text[rpc[2]:rpc[3]]
				contractID := model.MakeContractID(model.ContractThrift, methodName, methodName, svcName, "")
				out = append(out, model.Contract{
					ID: contractID, Type: model.ContractThrift, Role: model.RoleProvider,
					FilePath: filePath, Meta: map[string]any{basetypes.MetaService: svcName, basetypes.MetaMethod: methodName},
					Confidence: 0.9,
				})
			}
		}
	}

	out = append(out, e.extractConsumers(filePath, src)...)
	return out
}

// extractConsumers 扫描源码中的 New<Service>Client 调用并生成 consumer 契约。
func (e *ThriftExtractor) extractConsumers(filePath string, src []byte) []model.Contract {
	ext := strings.ToLower(filePath)
	if !strings.HasSuffix(ext, ".go") && !strings.HasSuffix(ext, ".py") &&
		!strings.HasSuffix(ext, ".java") && !strings.HasSuffix(ext, ".ts") &&
		!strings.HasSuffix(ext, ".js") {
		return nil
	}

	var out []model.Contract
	text := string(src)
	lines := strings.Split(text, "\n")

	for _, m := range clientRe.FindAllStringSubmatchIndex(text, -1) {
		svcName := text[m[2]:m[3]]
		lineNum := model.LineAtOffset(lines, m[0])
		contractID := model.MakeContractID(model.ContractThrift, svcName, "", svcName, "")
		out = append(out, model.Contract{
			ID:         contractID,
			Type:       model.ContractThrift,
			Role:       model.RoleConsumer,
			FilePath:   filePath,
			Line:       lineNum,
			Meta:       map[string]any{basetypes.MetaService: svcName, basetypes.MetaKind: "client"},
			Confidence: 0.85,
		})
	}
	return out
}
