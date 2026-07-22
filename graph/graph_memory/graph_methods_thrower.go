package graph_memory

import (
	"slices"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ThrowerErrorSurface exception thrower surface analysis (in-memory reference implementation),
// corresponding to the storage-layer ThrowerErrorSurfacer interface.
// 1. Iterates over all exception-throw edges, deduplicating and counting target nodes per thrower;
// 2. Then iterates over each thrower node's out-edges, extracting associated error message strings;
// The disk backend can merge both passes into a server-side grouped aggregation query to optimize performance.
func (g *Graph) ThrowerErrorSurface(pathPrefix string) []graph_store.ThrowerErrorRow {
	byThrower := map[string]*graph_store.ThrowerErrorRow{}
	addUnique := func(set []string, v string) []string {
		if slices.Contains(set, v) {
			return set
		}
		return append(set, v)
	}
	for e := range g.EdgesByKind(basetypes.EdgeThrows) {
		if e == nil {
			continue
		}
		if pathPrefix != "" && !strings.HasPrefix(e.SourceFile, pathPrefix) {
			continue
		}
		row, ok := byThrower[e.From]
		if !ok {
			file := e.SourceFile
			line := e.Line
			n := g.GetNode(e.From)
			if n != nil {
				if file == "" {
					file = n.FilePath
				}
				if line == 0 {
					line = n.StartLine
				}
			}
			row = &graph_store.ThrowerErrorRow{ThrowerID: e.From, FilePath: file, Line: line}
			byThrower[e.From] = row
		}
		row.Throws++
		row.ErrorTargets = addUnique(row.ErrorTargets, e.To)
	}
	for thrower, row := range byThrower {
		for _, e := range g.GetOutEdges(thrower) {
			if e == nil || e.Kind != basetypes.EdgeEmits {
				continue
			}
			n := g.GetNode(e.To)
			if n == nil || n.Kind != basetypes.KindString {
				continue
			}
			ctxLabel, _ := n.Meta[basetypes.MetaContext].(string)
			if ctxLabel != "error_msg" {
				continue
			}
			row.ErrorMsgs = addUnique(row.ErrorMsgs, n.Name)
		}
	}
	out := make([]graph_store.ThrowerErrorRow, 0, len(byThrower))
	for _, r := range byThrower {
		out = append(out, *r)
	}
	return out
}
