package modulelink

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

const manifestDependencyProvenance = "manifest_module_dependency"

// BindingDependencyInput contains one frozen binding snapshot and module context.
type BindingDependencyInput struct {
	Context       context.Context
	Graph         BindingDependencyReader
	Bindings      []graph_store.ImportBinding
	Specs         []manifest.Spec
	OwnModulePath string
}

// BindingDependencyReader provides snapshot reads required by dependency projection.
type BindingDependencyReader interface {
	graph_store.ContextReader
	graph_store.ContextNodeQueryReader
}

// BindingDependencyGraph provides reads and writes for direct projection callers.
type BindingDependencyGraph interface {
	BindingDependencyReader
	graph_store.ContextEdgeQueryReader
	graph_store.MutationWriter
}

// BuildBindingDependencies computes the desired file-to-module dependency edges.
func BuildBindingDependencies(input BindingDependencyInput) ([]*basetypes.Edge, error) {
	if input.Graph == nil || len(input.Bindings) == 0 || len(input.Specs) == 0 {
		return nil, nil
	}
	if input.Context == nil {
		return nil, graph_store.ErrNilContext
	}
	specs, matchers := moduleSpecIndex(input.Specs)
	targets, err := moduleTargetIndex(input.Context, input.Graph)
	if err != nil {
		return nil, err
	}
	desired := make([]*basetypes.Edge, 0)
	seen := make(map[string]struct{})
	for _, scoped := range groupBindingsByScope(input.Bindings) {
		owners, err := importbinding.FindSourceOwners(input.Context, input.Graph, scoped.codeScope, bindingFilePaths(scoped.bindings))
		if err != nil {
			return nil, err
		}
		ownerByPath := resolvedOwnersByKey(owners)
		sortBindings(scoped.bindings)
		for _, binding := range scoped.bindings {
			owner := ownerByPath[canonicalBindingPath(binding.FilePath)]
			matched := matchBindingSpecs(binding, specs, matchers)
			if owner == nil || len(matched) == 0 || shouldSkipModuleImport(binding.ImportPath, input.OwnModulePath) {
				continue
			}
			spec, candidates := dependencyCandidates(binding.ScopeID, matched, targets)
			found := len(candidates) > 0
			edge := moduleDependencyEdge(owner, binding, spec, candidates, found)
			key := strings.Join([]string{edge.From, spec.Ecosystem, spec.Path}, "\x00")
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			desired = append(desired, edge)
		}
	}
	return desired, nil
}

// ProjectBindingDependencies projects and reconciles dependencies for direct graph callers.
func ProjectBindingDependencies(input BindingDependencyInput) (int, error) {
	graph, ok := input.Graph.(BindingDependencyGraph)
	if !ok || graph == nil {
		return 0, nil
	}
	desired, err := BuildBindingDependencies(input)
	if err != nil {
		return 0, err
	}
	current, err := graph.QueryEdgesContext(input.Context, graph_store.EdgeQuery{Kinds: []basetypes.EdgeKind{basetypes.EdgeDependsOnModule}})
	if err != nil {
		return 0, err
	}
	result, err := ReconcileBindingDependencies(input.Context, graph, current, desired)
	return result.Added + result.Updated + result.Removed, err
}

type scopedBindings struct {
	codeScope scope.CodeScope
	bindings  []graph_store.ImportBinding
}

func groupBindingsByScope(bindings []graph_store.ImportBinding) []scopedBindings {
	indexed := make(map[string]*scopedBindings)
	keys := make([]string, 0)
	for _, binding := range bindings {
		key := bindingScopeKey(binding)
		group, exists := indexed[key]
		if !exists {
			group = &scopedBindings{codeScope: scope.CodeScope{WorkspaceID: binding.WorkspaceID, RepoPrefix: binding.RepoPrefix, ProjectID: binding.ProjectID, ScopeID: binding.ScopeID}}
			indexed[key] = group
			keys = append(keys, key)
		}
		group.bindings = append(group.bindings, binding)
	}
	sort.Strings(keys)
	result := make([]scopedBindings, 0, len(keys))
	for _, key := range keys {
		result = append(result, *indexed[key])
	}
	return result
}

func bindingScopeKey(binding graph_store.ImportBinding) string {
	return strings.Join([]string{binding.WorkspaceID, binding.RepoPrefix, binding.ProjectID, binding.ScopeID}, "\x00")
}

func sortBindings(bindings []graph_store.ImportBinding) {
	sort.SliceStable(bindings, func(i, j int) bool {
		left, right := bindings[i], bindings[j]
		if left.FilePath != right.FilePath {
			return left.FilePath < right.FilePath
		}
		if left.StartLine != right.StartLine {
			return left.StartLine < right.StartLine
		}
		if left.StartCol != right.StartCol {
			return left.StartCol < right.StartCol
		}
		return left.BindingOrdinal < right.BindingOrdinal
	})
}

func bindingFilePaths(bindings []graph_store.ImportBinding) []string {
	paths := make([]string, 0, len(bindings))
	for _, binding := range bindings {
		paths = append(paths, binding.FilePath)
	}
	return paths
}

func resolvedOwnersByKey(owners []importbinding.OwnerSelection) map[string]*basetypes.Node {
	result := make(map[string]*basetypes.Node)
	for _, owner := range owners {
		if owner.State == importbinding.OwnerResolved {
			result[owner.Key] = owner.Owner
		}
	}
	return result
}

type moduleTargetKey struct{ ecosystem, path, version, scopeID string }

func moduleTargetIndex(ctx context.Context, g graph_store.ContextReader) (map[moduleTargetKey][]string, error) {
	seq, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindModule)
	if err != nil {
		return nil, err
	}
	modules := make([]*basetypes.Node, 0)
	for node := range seq {
		modules = append(modules, node)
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

func moduleDependencyEdge(owner *basetypes.Node, binding graph_store.ImportBinding, spec manifest.Spec, candidateIDs []string, found bool) *basetypes.Edge {
	meta := map[string]any{basetypes.MetaProvenance: manifestDependencyProvenance}
	if found && len(candidateIDs) == 1 {
		target := basetypes.ToNodeFromID(candidateIDs[0])
		return &basetypes.Edge{From: owner.ID, To: target.ToNodeID(), Kind: basetypes.EdgeDependsOnModule, SourceFile: binding.FilePath, Line: binding.StartLine, SourceCol: binding.StartCol, Origin: basetypes.OriginASTResolved, Meta: meta}
	}
	target := basetypes.ToNode{NodeKind: basetypes.KindModule, Name: basetypes.ShortModuleName(spec.Path), PkgName: spec.Path, Language: spec.Ecosystem, Version: spec.Version, ScopeID: binding.ScopeID}
	meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonUnresolvedTarget
	meta[basetypes.MetaCandidateSource] = "module_identity_scope"
	if len(candidateIDs) > 1 {
		meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonAmbiguousFallback
		meta[basetypes.MetaCandidateCount] = len(candidateIDs)
		meta[basetypes.MetaCandidateIDs] = append([]string(nil), candidateIDs...)
		evidence := make([]basetypes.CandidateEvidence, 0, len(candidateIDs))
		for _, id := range candidateIDs {
			evidence = append(evidence, basetypes.CandidateEvidence{CandidateID: id, MatchType: "module_identity", Reason: "same_scope_identity_ambiguous", ImportPath: spec.Path})
		}
		meta[basetypes.MetaCandidateEvidence] = evidence
	}
	return &basetypes.Edge{From: owner.ID, To: target.ToNodeID(), Kind: basetypes.EdgeDependsOnModule, SourceFile: binding.FilePath, Line: binding.StartLine, SourceCol: binding.StartCol, Origin: basetypes.OriginASTInferred, Meta: meta}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

type moduleSpecKey struct{ ecosystem, path string }

func moduleSpecIndex(specs []manifest.Spec) (map[moduleSpecKey][]manifest.Spec, map[string]modulePathMatcher) {
	indexed := make(map[moduleSpecKey][]manifest.Spec, len(specs))
	paths := make(map[string][]string)
	for _, spec := range specs {
		key := moduleSpecKey{ecosystem: strings.TrimSpace(spec.Ecosystem), path: strings.Trim(spec.Path, "/")}
		if key.ecosystem == "" || key.path == "" || containsSpec(indexed[key], spec) {
			continue
		}
		indexed[key] = append(indexed[key], spec)
		if len(indexed[key]) == 1 {
			paths[key.ecosystem] = append(paths[key.ecosystem], key.path)
		}
	}
	matchers := make(map[string]modulePathMatcher, len(paths))
	for ecosystem, candidates := range paths {
		matchers[ecosystem] = newModulePathMatcher(candidates)
	}
	return indexed, matchers
}

func containsSpec(specs []manifest.Spec, want manifest.Spec) bool {
	for _, spec := range specs {
		if spec.Ecosystem == want.Ecosystem && spec.Path == want.Path && spec.Version == want.Version {
			return true
		}
	}
	return false
}

func matchBindingSpecs(binding graph_store.ImportBinding, specs map[moduleSpecKey][]manifest.Spec, matchers map[string]modulePathMatcher) []manifest.Spec {
	var matched []manifest.Spec
	for _, ecosystem := range bindingEcosystems(binding.Language) {
		path := matchers[ecosystem].match(binding.ImportPath)
		if path != "" {
			matched = append(matched, specs[moduleSpecKey{ecosystem: ecosystem, path: path}]...)
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].Ecosystem != matched[j].Ecosystem {
			return matched[i].Ecosystem < matched[j].Ecosystem
		}
		return matched[i].Version < matched[j].Version
	})
	return matched
}

func bindingEcosystems(language string) []string {
	switch language {
	case basetypes.LanguageGo:
		return []string{"go"}
	case basetypes.LanguageJavaScript, basetypes.LanguageTypeScript:
		return []string{"npm"}
	case basetypes.LanguagePython:
		return []string{"pypi"}
	case basetypes.LanguageRust:
		return []string{"cargo"}
	case basetypes.LanguagePHP:
		return []string{"composer"}
	case basetypes.LanguageRuby:
		return []string{"ruby"}
	case basetypes.LanguageElixir:
		return []string{"elixir"}
	case basetypes.LanguageJava, basetypes.LanguageKotlin:
		return []string{"gradle", "maven"}
	default:
		return nil
	}
}

func dependencyCandidates(scopeID string, matched []manifest.Spec, targets map[moduleTargetKey][]string) (manifest.Spec, []string) {
	selected := matched[0]
	if len(matched) > 1 {
		selected.Version = ""
	}
	var candidates []string
	for _, spec := range matched {
		candidates = append(candidates, targets[moduleTargetKey{ecosystem: spec.Ecosystem, path: spec.Path, version: spec.Version, scopeID: scopeID}]...)
	}
	sort.Strings(candidates)
	return selected, candidates
}

func shouldSkipModuleImport(importPath, ownModulePath string) bool {
	if importPath == "" {
		return true
	}
	return ownModulePath != "" && (importPath == ownModulePath || strings.HasPrefix(importPath, ownModulePath+"/"))
}
func canonicalBindingPath(value string) string {
	return strings.ReplaceAll(strings.TrimSpace(value), `\`, "/")
}

type modulePathMatcher struct{ paths map[string]struct{} }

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
