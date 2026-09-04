package codescan

import (
	"context"
	"path/filepath"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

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
