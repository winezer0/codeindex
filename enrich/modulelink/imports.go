package modulelink

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsemitter"
)

// LinkModuleImports iterates over all import nodes in the graph and generates external module dependency edges.
func LinkModuleImports(ctx context.Context, g graph_store.ContextGraphWriter, specs []manifest.Spec, ownModulePath string) (int, error) {
	if g == nil {
		return 0, nil
	}
	importNodes, err := collectImportNodes(ctx, g)
	if err != nil {
		return 0, err
	}
	return LinkModuleImportsIn(ctx, g, importNodes, specs, ownModulePath)
}

// LinkModuleImportsIn generates external module dependency edges for the specified set of import nodes.
func LinkModuleImportsIn(ctx context.Context, g graph_store.ContextGraphWriter, importNodes []*basetypes.Node, specs []manifest.Spec, ownModulePath string) (int, error) {
	return linkModuleImportsWithTargets(ctx, g, importNodes, specs, ownModulePath, nil)
}

// linkModuleImportsWithTargets prefers targets materialized in the current
// batch and lazily falls back to persisted canonical targets.
func linkModuleImportsWithTargets(ctx context.Context, g graph_store.ContextGraphWriter, importNodes []*basetypes.Node, specs []manifest.Spec, ownModulePath string, batchTargets map[moduleTargetKey][]string) (int, error) {
	if g == nil || len(specs) == 0 || len(importNodes) == 0 {
		return 0, nil
	}
	specByPath, matcher := moduleSpecIndex(specs)
	em := tsemitter.NewNodeEmitter(nil, "", "", "", nil)
	var persistedTargets map[moduleTargetKey][]string
	emitted := 0
	for _, node := range importNodes {
		if node == nil || node.Kind != basetypes.KindImport {
			continue
		}
		importPath, _ := node.Meta[basetypes.MetaPath].(string)
		if shouldSkipModuleImport(importPath, ownModulePath) {
			continue
		}
		matched := matcher.match(importPath)
		if matched == "" {
			continue
		}
		spec := specByPath[matched]
		key := moduleTargetKey{ecosystem: spec.Ecosystem, path: spec.Path, version: spec.Version, scopeID: node.ScopeID}
		candidateIDs, ok := batchTargets[key]
		if !ok {
			if persistedTargets == nil {
				var err error
				persistedTargets, err = moduleTargetIndex(ctx, g)
				if err != nil {
					return emitted, err
				}
			}
			candidateIDs, ok = persistedTargets[key]
		}
		edge := moduleDependencyEdge(em, node, spec, candidateIDs, ok)
		if err := g.AddEdgeContext(ctx, edge); err != nil {
			return emitted, err
		}
		emitted++
	}
	return emitted, nil
}

type moduleTargetKey struct {
	ecosystem string
	path      string
	version   string
	scopeID   string
}

func moduleTargetIndex(ctx context.Context, g graph_store.ContextReader) (map[moduleTargetKey][]string, error) {
	modules, err := g.NodesByKindContext(ctx, basetypes.KindModule)
	if err != nil {
		return nil, err
	}
	return moduleTargetIndexFromNodes(modules)
}
func moduleTargetIndexFromNodes(modules []*basetypes.Node) (map[moduleTargetKey][]string, error) {
	targets := make(map[moduleTargetKey][]string, len(modules))
	for _, node := range modules {
		if node == nil || node.ID == "" || node.ScopeID == "" || !basetypes.IsResolvedTarget(node.ID) {
			continue
		}
		key := moduleTargetKey{ecosystem: node.Language, path: node.PkgName, version: node.Version, scopeID: node.ScopeID}
		if !containsString(targets[key], node.ID) {
			targets[key] = append(targets[key], node.ID)
		}
	}
	for key := range targets {
		sort.Strings(targets[key])
	}
	return targets, nil
}
func moduleDependencyEdge(em *tsemitter.NodeEmitter, importNode *basetypes.Node, spec manifest.Spec, candidateIDs []string, found bool) *basetypes.Edge {
	if found && len(candidateIDs) == 1 {
		return em.Edge(tsemitter.EdgeSpec{
			From: importNode.ID, To: basetypes.ToNodeFromID(candidateIDs[0]),
			Kind: basetypes.EdgeDependsOnModule, SourceFile: importNode.FilePath, Line: importNode.StartLine,
		})
	}
	target := basetypes.ToNode{
		NodeKind: basetypes.KindModule,
		Name:     basetypes.ShortModuleName(spec.Path),
		PkgName:  spec.Path,
		Language: spec.Ecosystem,
		Version:  spec.Version,
		ScopeID:  importNode.ScopeID,
	}
	meta := map[string]any{
		basetypes.MetaResolverReason:  basetypes.ResolverReasonUnresolvedTarget,
		basetypes.MetaProvenance:      "manifest_module_dependency",
		basetypes.MetaCandidateSource: "module_identity_scope",
	}
	if len(candidateIDs) > 1 {
		meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonAmbiguousFallback
		meta[basetypes.MetaCandidateCount] = len(candidateIDs)
		meta[basetypes.MetaCandidateIDs] = append([]string(nil), candidateIDs...)
		evidence := make([]basetypes.CandidateEvidence, 0, len(candidateIDs))
		for _, candidateID := range candidateIDs {
			evidence = append(evidence, basetypes.CandidateEvidence{
				CandidateID: candidateID,
				MatchType:   "module_identity",
				Reason:      "same_scope_identity_ambiguous",
				ImportPath:  spec.Path,
			})
		}
		meta[basetypes.MetaCandidateEvidence] = evidence
	}
	edge := em.Edge(tsemitter.EdgeSpec{From: importNode.ID, To: target, Kind: basetypes.EdgeDependsOnModule, SourceFile: importNode.FilePath, Line: importNode.StartLine, Meta: meta})
	// A manifest dependency is factual, even when its target is not resolved;
	// it is not a speculative or synthetic code relation.
	delete(edge.Meta, basetypes.MetaSynthetic)
	delete(edge.Meta, basetypes.MetaSpeculative)
	// Manifest evidence establishes the relation, but not a concrete target;
	// represent that distinction as inferred rather than speculative.
	edge.Origin = basetypes.OriginASTInferred
	return edge
}
func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
func moduleSpecIndex(specs []manifest.Spec) (map[string]manifest.Spec, modulePathMatcher) {
	specByPath := make(map[string]manifest.Spec, len(specs))
	paths := make([]string, 0, len(specs))
	for _, spec := range specs {
		if _, ok := specByPath[spec.Path]; ok {
			continue
		}
		specByPath[spec.Path] = spec
		paths = append(paths, spec.Path)
	}
	return specByPath, newModulePathMatcher(paths)
}
func shouldSkipModuleImport(importPath, ownModulePath string) bool {
	if importPath == "" {
		return true
	}
	return ownModulePath != "" && (importPath == ownModulePath || strings.HasPrefix(importPath, ownModulePath+"/"))
}

type modulePathMatcher struct {
	paths map[string]struct{}
}

// newModulePathMatcher builds a module path prefix matcher.
func newModulePathMatcher(candidates []string) modulePathMatcher {
	paths := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		candidate = strings.Trim(candidate, "/")
		if candidate != "" {
			paths[candidate] = struct{}{}
		}
	}
	return modulePathMatcher{paths: paths}
}

// match returns the longest module path prefix for the given importPath.
func (m modulePathMatcher) match(importPath string) string {
	importPath = strings.Trim(importPath, "/")
	for importPath != "" {
		if _, ok := m.paths[importPath]; ok {
			return importPath
		}
		idx := strings.LastIndex(importPath, "/")
		if idx < 0 {
			break
		}
		importPath = importPath[:idx]
	}
	return ""
}
