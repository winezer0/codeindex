// Package trpc 提供 tRPC 框架路由契约提取功能。
//
// 支持两种模式：
//   - Provider: createTRPCRouter({ ... }) 内的过程定义
//   - Consumer: trpc.router.procedure.useQuery/useMutation 客户端调用
package trpc

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// TRPCExtractor 检测 tRPC 路由提供方和消费方模式。
type TRPCExtractor struct{}

var _ contracts2.Extractor = (*TRPCExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *TRPCExtractor) SupportedLanguages() []string {
	return []string{"typescript", "javascript"}
}

// Extract 扫描源码中的 tRPC 路由模式并返回契约。
func (e *TRPCExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	if !hasTRPCMarker(src) {
		return nil
	}

	lang := detectLanguage(filePath)
	if lang == "" {
		return nil
	}

	var out []contracts2.Contract
	text := string(src)
	lines := strings.Split(text, "\n")

	out = append(out, extractProviders(filePath, text, lines, lang, nodes)...)
	out = append(out, extractConsumers(filePath, text, lines, lang)...)

	return out
}

// extractProviders 提取 createTRPCRouter 定义中的过程契约。
func extractProviders(filePath string, text string, lines []string, lang string, nodes []*basetypes.Node) []contracts2.Contract {
	router := routerNameFromFile(filePath)
	if router == "" {
		return nil
	}

	fileNodes := filterFileNodes(filePath, nodes)

	var out []contracts2.Contract
	for _, m := range trpcProcAllRe.FindAllStringSubmatchIndex(text, -1) {
		proc := text[m[2]:m[3]]
		procType := findProcType(text, m[1])
		if procType == "" {
			procType = "query"
		}

		lineNum := lineAtOffset(lines, m[0])
		symbolID := findEnclosingSymbol(fileNodes, lineNum)

		contractID := contracts2.MakeContractID(contracts2.ContractHTTP, "trpc::"+router+"::"+proc, "RPC", "", "")
		out = append(out, contracts2.Contract{
			ID:        contractID,
			Type:      contracts2.ContractHTTP,
			Role:      contracts2.RoleProvider,
			SymbolID:  symbolID,
			FilePath:  filePath,
			Line:      lineNum,
			PkgName:   router,
			Meta: map[string]any{
				"procedure": proc,
				"router":    router,
				"type":      procType,
				"framework": "trpc",
				"language":  lang,
			},
			Confidence: 0.9,
		})
	}

	return out
}

// extractConsumers 提取 trpc.X.Y.useZ() 客户端调用契约。
func extractConsumers(filePath string, text string, lines []string, lang string) []contracts2.Contract {
	var out []contracts2.Contract

	for _, m := range trpcConsumerRe.FindAllStringSubmatchIndex(text, -1) {
		router := text[m[2]:m[3]]
		proc := text[m[4]:m[5]]
		clientType := text[m[6]:m[7]]

		procType := clientTypeToProcType(clientType)

		lineNum := lineAtOffset(lines, m[0])

		contractID := contracts2.MakeContractID(contracts2.ContractHTTP, "trpc::"+router+"::"+proc, "RPC", "", "")
		out = append(out, contracts2.Contract{
			ID:       contractID,
			Type:     contracts2.ContractHTTP,
			Role:     contracts2.RoleConsumer,
			FilePath: filePath,
			Line:     lineNum,
			PkgName:  router,
			Meta: map[string]any{
				"procedure": proc,
				"router":    router,
				"type":      procType,
				"framework": "trpc",
				"language":  lang,
			},
			Confidence: 0.9,
		})
	}

	return out
}

// clientTypeToProcType 将客户端调用类型映射到过程类型。
func clientTypeToProcType(clientType string) string {
	switch clientType {
	case "useQuery":
		return "query"
	case "useMutation":
		return "mutation"
	case "useSubscription":
		return "subscription"
	}
	return "query"
}

// findProcType 在过程定义后查找对应的类型（query/mutation/subscription）。
func findProcType(text string, endOffset int) string {
	rest := text[endOffset:]
	if idx := trpcTypeRe.FindStringSubmatchIndex(rest); idx != nil {
		return rest[idx[2]:idx[3]]
	}
	return ""
}

// routerNameFromFile 从文件路径提取路由名称（无扩展名的文件名）。
func routerNameFromFile(filePath string) string {
	base := filepath.Base(filePath)
	ext := filepath.Ext(base)
	return strings.TrimSuffix(base, ext)
}

// hasTRPCMarker 检查源码是否包含 tRPC 相关标记。
func hasTRPCMarker(src []byte) bool {
	text := string(src)
	return strings.Contains(text, "createTRPCRouter") ||
		strings.Contains(text, "trpc.") ||
		strings.Contains(text, ".router(")
}

// detectLanguage 根据文件扩展名检测语言。
func detectLanguage(filePath string) string {
	switch {
	case strings.HasSuffix(filePath, ".ts"), strings.HasSuffix(filePath, ".tsx"):
		return "typescript"
	case strings.HasSuffix(filePath, ".js"), strings.HasSuffix(filePath, ".jsx"):
		return "javascript"
	}
	return ""
}

// filterFileNodes 过滤出属于指定文件的节点。
func filterFileNodes(filePath string, nodes []*basetypes.Node) []*basetypes.Node {
	var result []*basetypes.Node
	for _, n := range nodes {
		if n != nil && n.FilePath == filePath {
			result = append(result, n)
		}
	}
	return result
}

// findEnclosingSymbol 查找包含指定行的最小节点。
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

// lineAtOffset 将字节偏移转换为行号。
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

var (
	trpcProcAllRe   = regexp.MustCompile(`(\w+)\s*:\s*(?:public|protected)Procedure`)
	trpcTypeRe      = regexp.MustCompile(`(query|mutation|subscription)\s*\(`)
	trpcConsumerRe  = regexp.MustCompile(`trpc\.(\w+)\.(\w+)\.(useQuery|useMutation|useSubscription)`)
)
