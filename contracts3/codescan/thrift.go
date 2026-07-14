// Package thrift 鎻愪緵 Apache Thrift 鏈嶅姟濂戠害鎻愬彇鍔熻兘銆?
package codescan

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/memstore"
)

// ThriftExtractor 妫€娴?Thrift 鏈嶅姟瀹氫箟鍜岃皟鐢ㄣ€?
type ThriftExtractor struct{}

var _ contracts3.Extractor = (*ThriftExtractor)(nil)

func (e *ThriftExtractor) SupportedLanguages() []string { return []string{"thrift", "go", "python", "java"} }

// clientRe 妫€娴?New<Service>Client 璋冪敤妯″紡銆?
var clientRe = regexp.MustCompile(`New(\w+)Client\s*\(`)

func (e *ThriftExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	var out []contracts3.Contract
	text := string(src)

	if strings.HasSuffix(filePath, ".thrift") {
		svcRe := regexp.MustCompile(`service\s+(\w+)(?:\s+extends\s+([\w.]+))?\s*\{`)
		rpcRe := regexp.MustCompile(`(?m)^\s*(?:oneway\s+)?[\w.]+\s+(\w+)\s*\(`)
		for _, svc := range svcRe.FindAllStringSubmatchIndex(text, -1) {
			svcName := text[svc[2]:svc[3]]
			for _, rpc := range rpcRe.FindAllStringSubmatchIndex(text, -1) {
				methodName := text[rpc[2]:rpc[3]]
				contractID := contracts3.MakeContractID(contracts3.ContractThrift, methodName, methodName, svcName, "")
				out = append(out, contracts3.Contract{
					ID: contractID, Type: contracts3.ContractThrift, Role: contracts3.RoleProvider,
					FilePath: filePath, Meta: map[string]any{"service": svcName, "method": methodName},
					Confidence: 0.9,
				})
			}
		}
	}

	out = append(out, e.extractConsumers(filePath, src)...)
	return out
}

// extractConsumers 鎵弿婧愮爜涓殑 New<Service>Client 璋冪敤骞剁敓鎴?consumer 濂戠害銆?
func (e *ThriftExtractor) extractConsumers(filePath string, src []byte) []contracts3.Contract {
	ext := strings.ToLower(filePath)
	if !strings.HasSuffix(ext, ".go") && !strings.HasSuffix(ext, ".py") &&
		!strings.HasSuffix(ext, ".java") && !strings.HasSuffix(ext, ".ts") &&
		!strings.HasSuffix(ext, ".js") {
		return nil
	}

	var out []contracts3.Contract
	text := string(src)
	lines := strings.Split(text, "\n")

	for _, m := range clientRe.FindAllStringSubmatchIndex(text, -1) {
		svcName := text[m[2]:m[3]]
		lineNum := contracts3.LineAtOffset(lines, m[0])
		contractID := contracts3.MakeContractID(contracts3.ContractThrift, svcName, "", svcName, "")
		out = append(out, contracts3.Contract{
			ID:         contractID,
			Type:       contracts3.ContractThrift,
			Role:       contracts3.RoleConsumer,
			FilePath:   filePath,
			Line:       lineNum,
			Meta:       map[string]any{"service": svcName, "kind": "client"},
			Confidence: 0.85,
		})
	}
	return out
}

func init() {
	contracts3.RegisterExtractor(&ThriftExtractor{})
}

