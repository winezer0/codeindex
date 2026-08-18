// Package wrapper provides HTTP client wrapper function chain inlining.
package wrapper

import (
	"context"
	"os"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	resolverconfidence "github.com/winezer0/codeindex/resolver/confidence"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// InlineWrappers identifies HTTP client wrapper functions and inlines them into concrete consumer contracts.
// Algorithm (BFS propagation):
// 1. Seed: consumer contracts whose path is /{param} are wrappers.
// 2. For each wrapper, iterate over callers and extract the first argument.
//   - Literal path → generate a new consumer contract.
//   - Identifier match → the caller is also a wrapper; add to queue.
//
// 3. Repeat until no new wrappers (max 8 passes).
func InlineWrappers(contracts []contractmodel.Contract, getInEdges func(string) []*basetypes.Edge, getNode func(string) *basetypes.Node, readSource func(*basetypes.Node) ([]byte, bool)) []contractmodel.Contract {
	if len(contracts) == 0 {
		return nil
	}

	var wrappers []string
	for _, c := range contracts {
		if c.Type == contractmodel.ContractHTTP && c.Role == contractmodel.RoleConsumer && c.SymbolID != "" {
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

	var added []contractmodel.Contract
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
					contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(method, arg.value)
					meta := map[string]any{
						basetypes.MetaPath:      canonicalPath,
						basetypes.MetaFramework: basetypes.FrameworkInlinedWrapper,
						basetypes.MetaWrapper:   wrapperID,
					}
					if len(paramNames) > 0 {
						meta[basetypes.MetaPathParams] = paramNames
					}
					added = append(added, contractmodel.Contract{
						ID:         contractID,
						Type:       contractmodel.ContractHTTP,
						Role:       contractmodel.RoleConsumer,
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

// argKind represents the call argument type.
type argKind int

const (
	argNone argKind = iota
	argLiteral
	argBareParam
)

// callArg represents a call argument.
type callArg struct {
	kind   argKind
	method string
	value  string
}

// isWrapperPath checks whether the path is a parameterized wrapper path.
func isWrapperPath(path string) bool {
	if path == "" {
		return false
	}
	return wrapperPathRE.MatchString(path)
}

var wrapperPathRE = regexp.MustCompile(`^/\{?[a-zA-Z][a-zA-Z0-9_]*\}?$`)

// extractFirstCallArg extracts the first call argument from source code.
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

	// Literal path
	if strings.HasPrefix(arg, "'") || strings.HasPrefix(arg, `"`) || strings.HasPrefix(arg, "`") {
		value := strings.Trim(arg, `'"`+"`")
		if strings.HasPrefix(value, "/") {
			return callArg{kind: argLiteral, value: value}
		}
	}

	// Match GET /path format
	if idx := strings.Index(arg, "/"); idx >= 0 {
		path := strings.TrimSpace(arg[idx:])
		path = strings.Trim(path, `'"`+"`")
		method := strings.ToUpper(strings.TrimSpace(arg[:idx]))
		return callArg{kind: argLiteral, method: method, value: path}
	}

	// Identifier match (argument passthrough)
	if isIdent(arg) {
		return callArg{kind: argBareParam, value: arg}
	}

	return callArg{}
}

// InlineWrappersFromStore inlines wrapper contracts directly based on graph_store.Store.
// Functionally equivalent to InlineWrappers, but accepts a graph_store.Store parameter directly
// and implements callback logic internally.
func InlineWrappersFromStore(ctx context.Context, contracts []contractmodel.Contract, store graph_store.Store) ([]contractmodel.Contract, error) {
	var callbackErr error
	result := InlineWrappers(contracts,
		func(nodeID string) []*basetypes.Edge {
			if callbackErr != nil {
				return nil
			}
			edges, err := store.GetInEdgesContext(ctx, nodeID)
			if err != nil {
				callbackErr = err
				return nil
			}
			return edges
		},
		func(nodeID string) *basetypes.Node {
			if callbackErr != nil {
				return nil
			}
			node, err := store.GetNodeContext(ctx, nodeID)
			if err != nil {
				callbackErr = err
				return nil
			}
			return node
		},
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
	return result, callbackErr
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
