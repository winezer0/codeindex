package passes

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// externalCallPrefix is the placeholder namespace for synthesized external-call nodes.
const externalCallPrefix = "external-call::"

// SynthesizeExternalCalls creates placeholder nodes for calls to unindexed external packages.
// Returns the number of edges redirected to synthesized nodes.
func SynthesizeExternalCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	synthesized := 0
	var reindexBatch []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || !isExternalTarget(e.To, e.Source) {
			continue
		}
		if strings.HasPrefix(e.To, externalCallPrefix) {
			continue
		}
		ecosystem, importPath := parseExternalTarget(e.To, e.Source)
		if importPath == "" {
			continue
		}
		nodeID := externalCallNodeID(ecosystem, importPath)
		if g.GetNode(nodeID) == nil {
			g.AddNode(&basetypes.Node{
				ID: nodeID, Kind: basetypes.KindModule, Name: importPath,
				Language: "external",
				Meta: map[string]any{
					"synthetic": true, "external_call": true,
					"import_path": importPath, "ecosystem": ecosystem,
				},
			})
		}
		oldTo := e.To
		e.To = nodeID
		e.Origin = basetypes.OriginTextMatched
		e.Confidence = 0.5
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
		synthesized++
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	return synthesized
}

func isExternalTarget(to, source string) bool {
	return strings.HasPrefix(to, "ext::") ||
		strings.HasPrefix(to, "dep::") ||
		basetypes.IsExternalSource(source)
}

func parseExternalTarget(target, source string) (ecosystem, importPath string) {
	switch {
	case source == basetypes.SourceStd:
		return "stdlib", basetypes.ParseUnifiedNodeID(target).PkgName
	case basetypes.IsKnownExternal(source):
		return "dep", basetypes.ParseUnifiedNodeID(target).PkgName
	case strings.HasPrefix(target, "dep::"):
		// TODO: ??? target ??????? dep::<path>?? edge.Source ????????????
		return "dep", strings.TrimPrefix(target, "dep::")
	case strings.HasPrefix(target, "ext::"):
		// TODO: ??? target ??????? ext::<path>?? edge.Source ????????????
		return "ext", strings.TrimPrefix(target, "ext::")
	}
	return "", ""
}

func externalCallNodeID(ecosystem, importPath string) string {
	return externalCallPrefix + ecosystem + "::" + importPath
}
