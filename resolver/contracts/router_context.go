package contracts

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

const maxRouterContextDepth = 16

type routerContextKey struct {
	file   string
	scope  string
	symbol string
}

type routerRelation struct {
	parent routerContextKey
	prefix string
	kind   string
	state  string
}

// resolveRouterContexts applies bounded router composition facts to provider contracts.
func resolveRouterContexts(ctx context.Context, graph graph_store.ContextGraphWriter, registry *contractmodel.Registry, repoPrefix string) error {
	var nodes []*basetypes.Node
	err := withContractReadSession(ctx, graph, func(reader graph_store.ContextReader) error {
		var err error
		nodes, err = graph_store.ReadAllNodesStrict(ctx, reader)
		return err
	})
	if err != nil {
		return err
	}
	relations := collectRouterRelations(nodes, repoPrefix)
	for _, contract := range registry.All() {
		if contract.Role != contractmodel.RoleProvider || contract.Type != contractmodel.ContractHTTP || contract.Meta == nil {
			continue
		}
		router, _ := contract.Meta[basetypes.MetaRouterSymbol].(string)
		scope, _ := contract.Meta[basetypes.MetaRouterScopeID].(string)
		if router == "" || scope == "" {
			continue
		}
		prefix, diagnostics := resolveRouterPrefix(routerContextKey{file: contract.FilePath, scope: scope, symbol: router}, relations)
		applyRouterContext(registry, contract, prefix, diagnostics)
	}
	return nil
}

// collectRouterRelations indexes scoped group, mount, and with relationships.
func collectRouterRelations(nodes []*basetypes.Node, repoPrefix string) map[routerContextKey][]routerRelation {
	relations := make(map[routerContextKey][]routerRelation)
	exports := collectRouterExports(nodes, repoPrefix)
	for _, node := range nodes {
		if node == nil || node.Meta == nil || (repoPrefix != "" && node.RepoPrefix != repoPrefix) {
			continue
		}
		if node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRouterFact {
			continue
		}
		operation, _ := node.Meta[basetypes.MetaRouterOperation].(string)
		if operation != basetypes.RouterOperationGroup && operation != basetypes.RouterOperationMount && operation != basetypes.RouterOperationWith {
			continue
		}
		child, _ := node.Meta[basetypes.MetaRouterSymbol].(string)
		parent, _ := node.Meta[basetypes.MetaRouterParent].(string)
		scope, _ := node.Meta[basetypes.MetaRouterScopeID].(string)
		prefix, _ := node.Meta[basetypes.MetaPath].(string)
		state, _ := node.Meta[basetypes.MetaRouterResolutionState].(string)
		if child == "" || parent == "" || scope == "" {
			continue
		}
		key := routerContextKey{file: node.FilePath, scope: scope, symbol: child}
		relation := routerRelation{parent: routerContextKey{file: node.FilePath, scope: scope, symbol: parent}, prefix: prefix, kind: operation, state: state}
		if operation == basetypes.RouterOperationMount {
			short := child
			if index := strings.LastIndexByte(short, '.'); index >= 0 {
				short = short[index+1:]
			}
			if targets := exports[short]; len(targets) == 1 {
				key = targets[0]
			}
		}
		relations[key] = append(relations[key], relation)
	}
	return relations
}

// collectRouterExports indexes exported router factories and their returned local routers.
func collectRouterExports(nodes []*basetypes.Node, repoPrefix string) map[string][]routerContextKey {
	exports := make(map[string][]routerContextKey)
	for _, node := range nodes {
		if node == nil || node.Meta == nil || (repoPrefix != "" && node.RepoPrefix != repoPrefix) {
			continue
		}
		if node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRouterFact || node.Meta[basetypes.MetaRouterOperation] != basetypes.RouterOperationExport {
			continue
		}
		name, _ := node.Meta[basetypes.MetaRouterSymbol].(string)
		local, _ := node.Meta[basetypes.MetaRouterParent].(string)
		scope, _ := node.Meta[basetypes.MetaRouterScopeID].(string)
		if name != "" && local != "" && scope != "" {
			exports[name] = append(exports[name], routerContextKey{file: node.FilePath, scope: scope, symbol: local})
		}
	}
	return exports
}

// resolveRouterPrefix follows one bounded parent chain and returns diagnostic reasons.
func resolveRouterPrefix(start routerContextKey, relations map[routerContextKey][]routerRelation) (string, []string) {
	current := start
	visited := map[routerContextKey]bool{}
	var parts []string
	for depth := 0; depth < maxRouterContextDepth; depth++ {
		if visited[current] {
			return joinRouterPathParts(parts), []string{basetypes.RouterDiagnosticContextCycle}
		}
		visited[current] = true
		matches := routerRelationsForKey(current, relations)
		if len(matches) == 0 {
			return joinRouterPathParts(parts), nil
		}
		if len(matches) > 1 {
			return joinRouterPathParts(parts), []string{basetypes.RouterDiagnosticUnresolvedRouter}
		}
		if matches[0].state == basetypes.RouterResolutionDynamic {
			return joinRouterPathParts(parts), []string{basetypes.RouterDiagnosticDynamicPath}
		}
		parts = append([]string{matches[0].prefix}, parts...)
		current = matches[0].parent
	}
	return joinRouterPathParts(parts), []string{basetypes.RouterDiagnosticContextTruncated}
}

// routerRelationsForKey applies exact, same-file, and unique cross-file lookup tiers.
func routerRelationsForKey(key routerContextKey, relations map[routerContextKey][]routerRelation) []routerRelation {
	if exact := relations[key]; len(exact) > 0 {
		return exact
	}
	var sameFile []routerRelation
	for candidate, values := range relations {
		if candidate.file == key.file && candidate.symbol == key.symbol {
			sameFile = append(sameFile, values...)
		}
	}
	if len(sameFile) > 0 {
		return sameFile
	}
	qualified := key.symbol
	if index := strings.LastIndexByte(qualified, '.'); index >= 0 {
		qualified = qualified[index+1:]
	}
	var crossFile []routerRelation
	for candidate, values := range relations {
		if candidate.symbol == qualified || strings.HasSuffix(candidate.symbol, "."+qualified) {
			crossFile = append(crossFile, values...)
		}
	}
	return crossFile
}

// applyRouterContext updates a contract path and preserves resolver diagnostics.
func applyRouterContext(registry *contractmodel.Registry, contract contractmodel.Contract, prefix string, diagnostics []string) {
	originalID := contract.ID
	contract.Meta = cloneContractMeta(contract.Meta)
	if len(diagnostics) > 0 {
		contract.Meta[basetypes.MetaRouterDiagnostics] = diagnostics
	}
	path, _ := contract.Meta[basetypes.MetaPath].(string)
	if prefix != "" && path != "" {
		path = joinRouterPaths(prefix, path)
		method, _ := contract.Meta[basetypes.MetaMethod].(string)
		contract.ID, path, _ = contractmodel.MakeHTTPContractID(method, path)
		contract.Meta[basetypes.MetaPath] = path
		contract.Meta[basetypes.MetaContractID] = contract.ID
	}
	registry.ReplaceInstance(originalID, contract)
}

// joinRouterPathParts joins ordered router prefix fragments.
func joinRouterPathParts(parts []string) string {
	result := ""
	for _, part := range parts {
		result = joinRouterPaths(result, part)
	}
	return result
}

// joinRouterPaths joins two route path fragments with one separator.
func joinRouterPaths(prefix, path string) string {
	if prefix == "" {
		return path
	}
	if path == "" {
		return prefix
	}
	return strings.TrimRight(prefix, "/") + "/" + strings.TrimLeft(path, "/")
}

// cloneContractMeta copies contract metadata before registry replacement.
func cloneContractMeta(meta map[string]any) map[string]any {
	clone := make(map[string]any, len(meta)+1)
	for key, value := range meta {
		clone[key] = value
	}
	return clone
}
