package passes

import (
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
		if isStructuredStdlibReceiverCall(e) {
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
				Source:      basetypes.NormalizeImportSource(e.Source),
				PkgName:     toNode.PkgName,
				Language:    toNode.Language,
				RepoPrefix:  toNode.RepoPrefix,
				WorkspaceID: toNode.WorkspaceID,
				ProjectID:   toNode.ProjectID,
				Meta: syntheticExternalCallMeta(e.Source, map[string]any{
					basetypes.MetaExternalCall: true,
					basetypes.MetaImportPath:   toNode.PkgName,
				}),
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

// isStructuredStdlibReceiverCall 判断标准库 receiver 方法调用是否已具备结构化目标。
func isStructuredStdlibReceiverCall(e *basetypes.Edge) bool {
	if e == nil || e.Source != basetypes.SourceStd {
		return false
	}
	toNode := basetypes.ParseToNode(e.To)
	if !toNode.IsResolved || toNode.PkgName == "" || toNode.TypeName == "" {
		return false
	}
	return toNode.Method != "" || toNode.NodeKind == basetypes.KindMethod
}

func buildExternalCallToNode(e *basetypes.Edge) (basetypes.ToNode, bool) {
	_, importPath := parseExternalTarget(e.To, e.Source)
	if importPath == "" {
		return basetypes.ToNode{}, false
	}

	oldTo := basetypes.ParseToNode(e.To)
	toNode := basetypes.ToNode{
		NodeKind:    chooseExternalCallKind(oldTo),
		Name:        externalCallName(oldTo, importPath),
		PkgName:     importPath,
		Language:    externalCallLanguage(oldTo),
		Version:     oldTo.Version,
		ImportType:  externalCallImportType(oldTo),
		RepoPrefix:  oldTo.RepoPrefix,
		WorkspaceID: oldTo.WorkspaceID,
		ProjectID:   oldTo.ProjectID,
		IsResolved:  true,
	}
	return toNode, true
}

func syntheticExternalCallMeta(source string, extra map[string]any) map[string]any {
	source = basetypes.NormalizeImportSource(source)
	meta := map[string]any{
		basetypes.MetaSynthetic: true,
		basetypes.MetaSource:    source,
	}
	for k, v := range extra {
		meta[k] = v
	}
	return meta
}

func isCanonicalExternalCallTarget(target string, g graph_store.Store) bool {
	tn := basetypes.ParseToNode(target)
	if !tn.IsResolved || tn.PkgName == "" {
		return false
	}
	if tn.NodeKind != basetypes.KindModule && tn.NodeKind != basetypes.KindFunction && tn.NodeKind != basetypes.KindMethod {
		return false
	}
	node := g.GetNode(target)
	if node == nil || node.Meta == nil {
		return false
	}
	synthetic, ok := node.Meta[basetypes.MetaSynthetic].(bool)
	if !ok || !synthetic {
		return false
	}
	externalCall, ok := node.Meta[basetypes.MetaExternalCall].(bool)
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
	return ""
}

func externalCallImportType(oldTo basetypes.ToNode) string {
	if oldTo.ImportType != "" {
		return oldTo.ImportType
	}
	return basetypes.ImportTypePackage
}

func isExternalTarget(to, source string) bool {
	return basetypes.IsExternalSource(source)
}

func parseExternalTarget(target, source string) (ecosystem, importPath string) {
	toNode := basetypes.ParseToNode(target)
	if toNode.PkgName == "" {
		return "", ""
	}
	if toNode.Ecosys != "" {
		return toNode.Ecosys, toNode.PkgName
	}
	if basetypes.IsExternalSource(source) {
		return source, toNode.PkgName
	}
	return "", ""
}
