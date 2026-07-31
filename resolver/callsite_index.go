package resolver

import (
	"path/filepath"

	"github.com/winezer0/parser/basetypes"
)

type callsiteKey struct {
	file string
	line int
}

// buildCallsiteIndex groups call edges by their source location for dataflow resolution.
func buildCallsiteIndex(edges []*basetypes.Edge) map[callsiteKey][]*basetypes.Edge {
	index := make(map[callsiteKey][]*basetypes.Edge)
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		key := callsiteKey{file: filepath.ToSlash(edge.SourceFile), line: edge.Line}
		index[key] = append(index[key], edge)
	}
	return index
}

// callsiteCalls returns calls emitted at the same location as edge.
func (ctx *ResolverContext) callsiteCalls(edge *basetypes.Edge) []*basetypes.Edge {
	if ctx == nil || edge == nil {
		return nil
	}
	key := callsiteKey{file: filepath.ToSlash(edge.SourceFile), line: edge.Line}
	return ctx.callsBySite[key]
}
