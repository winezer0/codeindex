package codescan

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

type parserRouteSite struct {
	filePath, framework, method, path string
	line, column                      int
}

// hasParserRouteBinding reports whether a parser route at the registration site already has a provider binding.
func hasParserRouteBinding(ctx context.Context, store memstore.ContextStore, site parserRouteSite) bool {
	if store == nil {
		return false
	}
	nodes, err := store.AllNodesContext(ctx)
	if err != nil {
		return false
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, store)
	if err != nil {
		return false
	}
	site.filePath = filepath.ToSlash(site.filePath)
	for _, node := range nodes {
		if !isParserRouteAt(node, site) {
			continue
		}
		if parserRouteHasProvider(node, edges, nodes) {
			return true
		}
	}
	return false
}

// isParserRouteAt matches a parser route to one fallback registration site.
func isParserRouteAt(node *basetypes.Node, site parserRouteSite) bool {
	if node == nil || node.Kind != basetypes.KindEvent || node.Meta == nil {
		return false
	}
	if filepath.ToSlash(node.FilePath) != site.filePath || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
		return false
	}
	if site.line > 0 && node.StartLine != site.line {
		return false
	}
	if site.column > 0 && node.StartCol != site.column {
		return false
	}
	if value, _ := node.Meta[basetypes.MetaFramework].(string); site.framework != "" && value != site.framework {
		return false
	}
	if value, _ := node.Meta[basetypes.MetaHTTPMethod].(string); !strings.EqualFold(value, site.method) {
		return false
	}
	if value, _ := node.Meta[basetypes.MetaPath].(string); value != site.path {
		return false
	}
	return true
}

// parserRouteHasProvider reports whether a parser route has a resolved or resolvable provider.
func parserRouteHasProvider(node *basetypes.Node, edges []*basetypes.Edge, nodes []*basetypes.Node) bool {
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeProvides && edge.To == node.ID && edge.From != "" {
			return true
		}
	}
	for _, candidate := range routeHandlerCandidates(node) {
		for _, source := range nodes {
			if source == nil || source.FilePath != node.FilePath || !isCallableNode(source) {
				continue
			}
			if source.Name == candidate || source.QualName == candidate || source.ID == candidate {
				return true
			}
		}
	}
	return false
}

// routeHandlerCandidates returns parser-provided route handler names.
func routeHandlerCandidates(node *basetypes.Node) []string {
	if node == nil || node.Meta == nil {
		return nil
	}
	values, _ := node.Meta[basetypes.MetaRouteHandlers].([]string)
	return values
}

// isCallableNode reports whether a node can be used as a route provider.
func isCallableNode(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	switch node.Kind {
	case basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure, basetypes.KindType:
		return true
	default:
		return false
	}
}

// hasParserGinRoute reports whether the parser already emitted a Gin route event at a source line.
func hasParserGinRoute(ctx context.Context, store memstore.ContextStore, filePath string, line int, handler string) bool {
	return hasParserRouteAtLine(ctx, store, filePath, line, basetypes.FrameworkGin, handler)
}

// hasParserRouteAtLine reports whether a parser route event already covers a source registration.
func hasParserRouteAtLine(ctx context.Context, store memstore.ContextStore, filePath string, line int, framework, handler string) bool {
	if store == nil {
		return false
	}
	nodes, err := store.AllNodesContext(ctx)
	if err != nil {
		return false
	}
	filePath = filepath.ToSlash(filePath)
	for _, node := range nodes {
		if node == nil || node.Kind != basetypes.KindEvent || node.Meta == nil {
			continue
		}
		if filepath.ToSlash(node.FilePath) != filePath {
			continue
		}
		if node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute || node.Meta[basetypes.MetaFramework] != framework {
			continue
		}
		if line > 0 && node.StartLine == line {
			return true
		}
		if handler != "" {
			for _, candidate := range routeHandlerNames(node.Meta[basetypes.MetaRouteHandlers]) {
				if candidate == handler {
					return true
				}
			}
		}
	}
	return false
}
func routeHandlerNames(value any) []string {
	values, _ := value.([]string)
	return values
}
