// Package wrapper 提供 HTTP 客户端 Wrapper 函数链展开功能。
package wrapper

import (
	"os"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/pkg/contractmodel"
	resolverconfidence "github.com/winezer0/codeindex/resolver/confidence"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// InlineWrappers 识别 HTTP 客户端 Wrapper 函数并展开为具体的消费者契约。
// 算法（BFS 传播）：
// 1. 种子：路径为 /{param} 的消费者契约是 Wrapper
// 2. 对每个 Wrapper，遍历调用方，提取第一个参数
//   - 字面量路径 → 生成新的消费者契约
//   - 标识符匹配 → 调用方也是 Wrapper，加入队列
//
// 3. 重复直到没有新 Wrapper（最多 8 轮）
func InlineWrappers(contracts []model.Contract, getInEdges func(string) []*basetypes.Edge, getNode func(string) *basetypes.Node, readSource func(*basetypes.Node) ([]byte, bool)) []model.Contract {
	if len(contracts) == 0 {
		return nil
	}

	var wrappers []string
	for _, c := range contracts {
		if c.Type == model.ContractHTTP && c.Role == model.RoleConsumer && c.SymbolID != "" {
			if path, ok := c.Meta[basetypes.MetaPath].(string); ok && isWrapperPath(path) {
				wrappers = append(wrappers, c.SymbolID)
			}
		}
	}

	if len(wrappers) == 0 {
		return nil
	}

	seen := make(map[string]bool)
	for _, w := range wrappers {
		seen[w] = true
	}

	var added []model.Contract
	maxPasses := 8

	for pass := 0; pass < maxPasses && len(wrappers) > 0; pass++ {
		var next []string
		for _, wrapperID := range wrappers {
			edges := getInEdges(wrapperID)
			for _, edge := range edges {
				if edge.Kind != basetypes.EdgeCalls {
					continue
				}
				caller := getNode(edge.From)
				if caller == nil {
					continue
				}
				src, ok := readSource(caller)
				if !ok {
					continue
				}
				arg := extractFirstCallArg(src, edge.Line, wrapperID, caller.Language)
				switch arg.kind {
				case argLiteral:
					method := arg.method
					if method == "" {
						method = "GET"
					}
					contractID, canonicalPath, paramNames := model.MakeHTTPContractID(method, arg.value)
					meta := map[string]any{
						basetypes.MetaPath:      canonicalPath,
						basetypes.MetaFramework: "inlined-wrapper",
						basetypes.MetaWrapper:   wrapperID,
					}
					if len(paramNames) > 0 {
						meta[basetypes.MetaPathParams] = paramNames
					}
					added = append(added, model.Contract{
						ID:         contractID,
						Type:       model.ContractHTTP,
						Role:       model.RoleConsumer,
						SymbolID:   caller.ID,
						FilePath:   caller.FilePath,
						Line:       edge.Line,
						Meta:       meta,
						Confidence: resolverconfidence.StrongEvidence,
					})
				case argBareParam:
					if !seen[caller.ID] {
						seen[caller.ID] = true
						next = append(next, caller.ID)
					}
				}
			}
		}
		wrappers = next
	}

	return added
}

// argKind 表示调用参数类型。
type argKind int

const (
	argNone argKind = iota
	argLiteral
	argBareParam
)

// callArg 表示调用参数。
type callArg struct {
	kind   argKind
	method string
	value  string
}

// isWrapperPath 判断路径是否为参数化 Wrapper 路径。
func isWrapperPath(path string) bool {
	if path == "" {
		return false
	}
	return wrapperPathRE.MatchString(path)
}

var wrapperPathRE = regexp.MustCompile(`^/\{?[a-zA-Z][a-zA-Z0-9_]*\}?$`)

// extractFirstCallArg 从源码提取第一个调用参数。
func extractFirstCallArg(src []byte, line int, wrapperName string, lang string) callArg {
	lines := strings.Split(string(src), "\n")
	if line < 1 || line > len(lines) {
		return callArg{}
	}

	lineContent := lines[line-1]
	re := regexp.MustCompile(regexp.QuoteMeta(wrapperName) + `\((.+?)\)`)
	m := re.FindStringSubmatch(lineContent)
	if len(m) < 2 {
		return callArg{}
	}

	arg := strings.TrimSpace(m[1])

	// 字面量路径
	if strings.HasPrefix(arg, "'") || strings.HasPrefix(arg, `"`) || strings.HasPrefix(arg, "`") {
		value := strings.Trim(arg, `'"`+"`")
		if strings.HasPrefix(value, "/") {
			return callArg{kind: argLiteral, value: value}
		}
	}

	// 匹配 GET /path 格式
	if idx := strings.Index(arg, "/"); idx >= 0 {
		path := strings.TrimSpace(arg[idx:])
		path = strings.Trim(path, `'"`+"`")
		method := strings.ToUpper(strings.TrimSpace(arg[:idx]))
		return callArg{kind: argLiteral, method: method, value: path}
	}

	// 标识符匹配（参数传递）
	if isIdent(arg) {
		return callArg{kind: argBareParam, value: arg}
	}

	return callArg{}
}

// InlineWrappersFromStore 基于 memstore.Store 直接展开 Wrapper 契约。
// 与 InlineWrappers 功能相同，但直接接受 memstore.Store 参数，内部实现回调逻辑。
func InlineWrappersFromStore(contracts []model.Contract, store memstore.Store) []model.Contract {
	return InlineWrappers(contracts,
		func(nodeID string) []*basetypes.Edge { return store.GetInEdges(nodeID) },
		func(nodeID string) *basetypes.Node { return store.GetNode(nodeID) },
		func(n *basetypes.Node) ([]byte, bool) {
			if n == nil || n.FilePath == "" {
				return nil, false
			}
			data, err := os.ReadFile(n.FilePath)
			if err != nil {
				return nil, false
			}
			return data, true
		},
	)
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 && !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_') {
			return false
		}
		if i > 0 && !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}
