package passes

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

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
		if isCanonicalExternalCallTarget(e.To, g) {
			continue
		}
		toNode, ok := buildExternalCallToNode(e)
		if !ok {
			continue
		}
		nodeID := toNode.ToNodeID()
		if g.GetNode(nodeID) == nil {
			g.AddNode(&basetypes.Node{
				ID:          nodeID,
				Kind:        toNode.NodeKind,
				Name:        toNode.Name,
				PkgName:     toNode.PkgName,
				Language:    toNode.Language,
				Ecosys:      toNode.Ecosys,
				RepoPrefix:  toNode.RepoPrefix,
				WorkspaceID: toNode.WorkspaceID,
				ProjectID:   toNode.ProjectID,
				Meta: map[string]any{
					"synthetic":     true,
					"external_call": true,
					"import_path":   toNode.PkgName,
					"ecosystem":     toNode.Ecosys,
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

func buildExternalCallToNode(e *basetypes.Edge) (basetypes.ToNode, bool) {
	ecosystem, importPath := parseExternalTarget(e.To, e.Source)
	if importPath == "" {
		return basetypes.ToNode{}, false
	}

	oldTo := basetypes.ParseToNode(e.To)
	toNode := basetypes.ToNode{
		NodeKind:    chooseExternalCallKind(oldTo),
		Name:        externalCallName(oldTo, importPath),
		PkgName:     importPath,
		Language:    externalCallLanguage(oldTo),
		Ecosys:      externalCallEcosystem(oldTo, ecosystem),
		Version:     oldTo.Version,
		ImportType:  externalCallImportType(oldTo),
		RepoPrefix:  oldTo.RepoPrefix,
		WorkspaceID: oldTo.WorkspaceID,
		ProjectID:   oldTo.ProjectID,
		IsResolved:  true,
	}
	return toNode, true
}

func isCanonicalExternalCallTarget(target string, g graph_store.Store) bool {
	tn := basetypes.ParseToNode(target)
	if !tn.IsResolved || tn.PkgName == "" || tn.Ecosys == "" {
		return false
	}
	if tn.NodeKind != basetypes.KindModule && tn.NodeKind != basetypes.KindFunction && tn.NodeKind != basetypes.KindMethod {
		return false
	}
	node := g.GetNode(target)
	if node == nil || node.Meta == nil {
		return false
	}
	synthetic, ok := node.Meta["synthetic"].(bool)
	if !ok || !synthetic {
		return false
	}
	externalCall, ok := node.Meta["external_call"].(bool)
	return ok && externalCall
}

func chooseExternalCallKind(oldTo basetypes.ToNode) basetypes.NodeKind {
	switch oldTo.NodeKind {
	case basetypes.KindFunction, basetypes.KindMethod:
		return oldTo.NodeKind
	default:
		return basetypes.KindModule
	}
}

func externalCallName(oldTo basetypes.ToNode, importPath string) string {
	if oldTo.Method != "" {
		return oldTo.Method
	}
	if oldTo.Name != "" {
		return oldTo.Name
	}
	return importPath
}

func externalCallLanguage(oldTo basetypes.ToNode) string {
	if oldTo.Language != "" {
		return oldTo.Language
	}
	return "external"
}

func externalCallEcosystem(oldTo basetypes.ToNode, fallback string) string {
	if oldTo.Ecosys != "" {
		return oldTo.Ecosys
	}
	return fallback
}

func externalCallImportType(oldTo basetypes.ToNode) string {
	if oldTo.ImportType != "" {
		return oldTo.ImportType
	}
	return basetypes.ImportTypePackage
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
		return "dep", strings.TrimPrefix(target, "dep::")
	case strings.HasPrefix(target, "ext::"):
		return "ext", strings.TrimPrefix(target, "ext::")
	}
	return "", ""
}
