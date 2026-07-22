package graph_memory

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ExtractCandidates candidate node extraction (in-memory reference implementation),
// corresponding to the ExtractCandidatesScanner storage interface.
// Iterates over all function and method nodes, performing multi-dimensional threshold
// filtering in memory. Counts unique upstream callers and unique downstream callees
// within the specified edge kind range, then outputs qualifying candidate node rows.
func (g *Graph) ExtractCandidates(
	kinds []basetypes.EdgeKind,
	minLines, minCallers, minFanOut int,
	pathPrefix string,
) []graph_store.ExtractCandidateRow {
	if len(kinds) == 0 {
		return nil
	}
	kset := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		kset[k] = struct{}{}
	}
	if len(kset) == 0 {
		return nil
	}
	var out []graph_store.ExtractCandidateRow
	for _, n := range g.NodesByKinds([]basetypes.NodeKind{basetypes.KindFunction, basetypes.KindMethod}) {
		if n == nil {
			continue
		}
		if pathPrefix != "" && !strings.HasPrefix(n.FilePath, pathPrefix) {
			continue
		}
		if n.StartLine == 0 || n.EndLine == 0 {
			continue
		}
		lineCount := n.EndLine - n.StartLine + 1
		if lineCount < minLines {
			continue
		}
		callerSet := make(map[string]struct{})
		for _, e := range g.GetInEdges(n.ID) {
			if e == nil {
				continue
			}
			if _, ok := kset[e.Kind]; !ok {
				continue
			}
			callerSet[e.From] = struct{}{}
		}
		if len(callerSet) < minCallers {
			continue
		}
		calleeSet := make(map[string]struct{})
		for _, e := range g.GetOutEdges(n.ID) {
			if e == nil {
				continue
			}
			if _, ok := kset[e.Kind]; !ok {
				continue
			}
			calleeSet[e.To] = struct{}{}
		}
		if len(calleeSet) < minFanOut {
			continue
		}
		out = append(out, graph_store.ExtractCandidateRow{
			NodeID:      n.ID,
			Name:        n.Name,
			FilePath:    n.FilePath,
			StartLine:   n.StartLine,
			EndLine:     n.EndLine,
			LineCount:   lineCount,
			CallerCount: len(callerSet),
			FanOut:      len(calleeSet),
		})
	}
	return out
}
