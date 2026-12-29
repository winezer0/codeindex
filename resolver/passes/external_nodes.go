package passes

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
	"github.com/winezer0/parser/langmeta/system"
)

// ensureExternalCallNode ensures the structured external-call target node is present in graph storage.
// It returns the reindex description when the edge target is normalized.
func ensureExternalCallNode(ctx context.Context, g graph_store.ContextGraphWriter, e *basetypes.Edge, moduleClass basetypes.ModuleClass) (bool, error) {
	toNode := basetypes.ToNodeFromID(e.To)
	if !isResolvedImportTarget(toNode) {
		return false, nil
	}
	fallback, err := graph_store.ReadNodeStrict(ctx, g, e.From)
	if err != nil {
		return false, err
	}
	inheritExternalScope(&toNode, fallback)
	normalizeExternalPersistenceTarget(&toNode)
	// ParseToNode preserves the original canonical ID. Clear it after adding
	// inherited identity fields so ToNodeID regenerates the canonical target.
	toNode.ID = ""
	node, err := materializeExternalCallNode(ctx, g, toNode, moduleClass, fallback)
	if err != nil {
		return false, err
	}
	return graph_store.EnsureResolvedTargetAndRetargetEdge(ctx, g, node, e)
}
func materializeExternalCallNode(ctx context.Context, g graph_store.ContextGraphWriter, toNode basetypes.ToNode, moduleClass basetypes.ModuleClass, fallback *basetypes.Node) (*basetypes.Node, error) {
	normalizeExternalPersistenceTarget(&toNode)
	node, err := graph_store.MaterializeExternalNode(toNode)
	if err != nil {
		return nil, err
	}
	registry, _ := g.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx, registry, node, fallback); err != nil {
		return nil, fmt.Errorf("populate external node scope node=%q fallback=%q: %w", node.ScopeID, nodeScopeID(fallback), err)
	}
	node.InitNodeID()
	node.ModuleClass = moduleClass
	node.ResolutionState = basetypes.ResolutionExternal
	node.DeclarationOrigin = basetypes.DeclarationSynthetic
	node.Meta = syntheticExternalCallMeta(map[string]any{
		basetypes.MetaExternalCall: true,
		basetypes.MetaImportPath:   toNode.PkgName,
	})
	system.AnnotateNodeAvailability(node)
	return node, nil
}

// normalizeExternalPersistenceTarget keeps synthetic external nodes representable by basetypes.Node.
// Node has no separate Method or unresolved-location fields, so those parser-only dimensions must not
// make the persisted node disagree with its canonical ID.
func normalizeExternalPersistenceTarget(toNode *basetypes.ToNode) {
	if toNode == nil {
		return
	}
	if toNode.NodeKind == basetypes.KindMethod && toNode.Name == "" {
		toNode.Name = toNode.Method
	}
	*toNode = basetypes.CanonicalExternalTarget(*toNode)
	toNode.Method = ""
	toNode.ImportType = ""
	toNode.Alias = ""
	toNode.Version = ""
	toNode.PosIndex = 0
	toNode.FilePath = ""
	toNode.StartLine = 0
	toNode.StartCol = 0
}
func nodeScopeID(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.ScopeID
}
func inheritExternalScope(toNode *basetypes.ToNode, fallback *basetypes.Node) {
	if toNode == nil || fallback == nil || toNode.ScopeID != "" {
		return
	}
	toNode.ScopeID = fallback.ScopeID
}

// normalizeExternalEdgeProvenance fills in provenance information for synthetic external node edges.
func normalizeExternalEdgeProvenance(e *basetypes.Edge) bool {
	oldOrigin := e.Origin
	if e.Origin == "" || e.Origin == basetypes.OriginTextMatched {
		// The parser supplied a structured external import target; this is weaker
		// than a local symbol match but is not name-only text matching.
		e.Origin = basetypes.OriginASTInferred
	}
	return e.Origin != oldOrigin
}
func syntheticExternalCallMeta(extra map[string]any) map[string]any {
	meta := map[string]any{
		basetypes.MetaSynthetic: true,
	}
	for k, v := range extra {
		meta[k] = v
	}
	return meta
}
func isCanonicalExternalCallTarget(ctx context.Context, target string, g graph_store.ContextReader) (bool, error) {
	tn := basetypes.ToNodeFromID(target)
	if !tn.IsResolved || tn.PkgName == "" {
		return false, nil
	}
	if tn.NodeKind != basetypes.KindModule && tn.NodeKind != basetypes.KindFunction && tn.NodeKind != basetypes.KindMethod {
		return false, nil
	}
	node, err := graph_store.ReadNodeStrict(ctx, g, target)
	if err != nil {
		return false, err
	}
	if node == nil || node.Meta == nil {
		return false, nil
	}
	synthetic, ok := node.Meta[basetypes.MetaSynthetic].(bool)
	if !ok || !synthetic {
		return false, nil
	}
	externalCall, ok := node.Meta[basetypes.MetaExternalCall].(bool)
	return ok && externalCall, nil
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
func isExternalTarget(to string, moduleClass basetypes.ModuleClass) bool {
	_, ok := externalTargetClass(&basetypes.Edge{To: to, TargetModuleClass: moduleClass})
	return ok
}

// externalTargetClass returns the definitive module class of an external call target.
func externalTargetClass(e *basetypes.Edge) (basetypes.ModuleClass, bool) {
	if e == nil {
		return basetypes.ModuleUnknown, false
	}
	toNode := basetypes.ToNodeFromID(e.To)
	language := externalCallLanguage(toNode)
	if language == "" {
		language = basetypes.LanguageGo
	}
	moduleClass := e.TargetModuleClass
	if basetypes.IsExternalModuleClass(moduleClass) {
		if moduleClass == basetypes.ModuleStandardLibrary && isCallableStdlibTarget(toNode) && !knownStdlibExternalTarget(e, toNode, language, true) {
			return basetypes.ModuleUnknown, false
		}
		return moduleClass, true
	}
	if !isResolvedImportTarget(toNode) {
		if toNode.IsResolved || toNode.PkgName == "" ||
			e.ResolutionEvidence&basetypes.EvidenceExplicitImport == 0 ||
			!stdlib.IsStdLib(language, toNode.PkgName) ||
			!knownStdlibExternalTarget(e, toNode, language, true) {
			return basetypes.ModuleUnknown, false
		}
		return basetypes.ModuleStandardLibrary, true
	}
	if stdlib.IsStdLib(language, toNode.PkgName) && (!isCallableStdlibTarget(toNode) || knownStdlibExternalTarget(e, toNode, language, true)) {
		return basetypes.ModuleStandardLibrary, true
	}
	return basetypes.ModuleUnknown, false
}
func isCallableStdlibTarget(target basetypes.ToNode) bool {
	if target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindMethod {
		return false
	}
	return true
}

// isResolvedImportTarget checks whether the ToNode is a structured import target without a local file.
func isResolvedImportTarget(toNode basetypes.ToNode) bool {
	if !toNode.IsResolved || toNode.PkgName == "" || toNode.FilePath != "" {
		return false
	}
	switch toNode.NodeKind {
	case basetypes.KindModule, basetypes.KindFunction, basetypes.KindMethod:
		return true
	}
	return false
}
func parseExternalTarget(target string, moduleClass basetypes.ModuleClass) string {
	toNode := basetypes.ToNodeFromID(target)
	if toNode.PkgName == "" {
		return ""
	}
	if basetypes.IsExternalModuleClass(moduleClass) {
		return toNode.PkgName
	}
	return ""
}
