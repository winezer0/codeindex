package callablepolicy

import (
	"fmt"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// FactsFromNode converts indexed declaration facts into the policy model.
func FactsFromNode(node, owner *basetypes.Node) CallableFacts {
	if node == nil {
		return CallableFacts{AccessBoundaryState: basetypes.AccessBoundaryStateUnknown}
	}
	visibility, _ := nodeMeta(node, basetypes.MetaVisibility).(string)
	visibility, boundaries := accessFacts(node, visibility)
	state := node.AccessBoundaryState
	if state == "" {
		// In-memory fixtures predate persisted state and represent materialized facts.
		state = basetypes.AccessBoundaryStateComplete
	}
	if state != basetypes.AccessBoundaryStateComplete && state != basetypes.AccessBoundaryStateIncomplete && state != basetypes.AccessBoundaryStateParsed && state != basetypes.AccessBoundaryStateUnknown {
		state = basetypes.AccessBoundaryStateUnknown
	}
	facts := CallableFacts{
		Language: nodeLanguage(node), Visibility: visibility, Owner: Owner(node), Package: Package(node),
		Unit: InternalUnit(node), Module: Module(node), Assembly: assemblyIdentity(node), CompilationModule: compilationModuleIdentity(node), File: normalizePath(nodeFile(node)),
		Static: optionalNodeBool(node, basetypes.MetaIsStatic), Constructor: constructorFact(node),
		ExplicitExport: optionalNodeBool(node, basetypes.MetaIsExported), AccessBoundaries: boundaries, AccessBoundaryState: state,
	}
	if owner != nil {
		facts.FriendOwners = stringSliceMeta(owner, basetypes.MetaFriendOwners)
	}
	return facts
}

// ContextFromNodes converts caller and callsite facts into the policy model.
func ContextFromNodes(edge *basetypes.Edge, caller *basetypes.Node, language string, subtype OptionalBool) CallContext {
	unit := InternalUnit(caller)
	return CallContext{
		Language: language, CallerOwner: Owner(caller), CallerPackage: Package(caller),
		CallerUnit: unit, CallerModule: Module(caller), CallerFile: normalizePath(nodeFile(caller)),
		CallerProject: projectIdentity(caller), CallerCompilationModule: compilationModuleIdentity(caller), CallerAssembly: assemblyIdentity(caller), CallerCrate: crateIdentity(caller),
		StaticDispatch: optionalEdgeBool(edge, basetypes.MetaIsStaticAccess),
		Constructor:    optionalEdgeBool(edge, basetypes.MetaIsConstructor), CallerSubtype: subtype,
	}
}

func projectIdentity(node *basetypes.Node) string {
	if node == nil || node.ProjectID == "" {
		return ""
	}
	return strings.Join([]string{node.WorkspaceID, node.RepoPrefix, node.ProjectID}, "::")
}

func compilationModuleIdentity(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if value, ok := nodeMeta(node, basetypes.MetaModuleName).(string); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	if node.UnitKind == "" || node.UnitKind == basetypes.CodeUnitKindModule || node.UnitKind == basetypes.CodeUnitKindPackage || node.UnitKind == basetypes.CodeUnitKindNamespace {
		return InternalUnit(node)
	}
	return ""
}

func assemblyIdentity(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if value, ok := nodeMeta(node, "assembly_id").(string); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	if node.UnitKind == "" || node.UnitKind == basetypes.CodeUnitKindNamespace || node.UnitKind == basetypes.CodeUnitKindPackage {
		return InternalUnit(node)
	}
	return ""
}

func crateIdentity(node *basetypes.Node) string {
	if node != nil && node.UnitKind == basetypes.CodeUnitKindCrate {
		return node.UnitID
	}
	return ""
}

// MergeDecisions preserves rejection priority across a container chain.
func MergeDecisions(left, right Decision) Decision {
	if left.Compatibility == Rejected {
		return left
	}
	if right.Compatibility == Rejected || left.Compatibility == Compatible {
		return right
	}
	return left
}

// CacheKey returns the identity of every policy input fact.
func CacheKey(edge *basetypes.Edge, caller, candidate *basetypes.Node, language string, subtype OptionalBool) string {
	return strings.Join([]string{
		language, Owner(caller), Package(caller), InternalUnit(caller), Module(caller), projectIdentity(caller), nodeFile(caller),
		DeclarationCacheKey(candidate),
		fmt.Sprint(edgeMeta(edge, basetypes.MetaIsStaticAccess)), fmt.Sprint(edgeMeta(edge, basetypes.MetaIsConstructor)),
		fmt.Sprint(subtype.Known), fmt.Sprint(subtype.Value),
	}, "\x00")
}

// DeclarationCacheKey returns every declaration fact that can affect policy evaluation.
func DeclarationCacheKey(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return strings.Join([]string{
		nodeLanguage(node), Owner(node), Package(node), InternalUnit(node), Module(node), nodeFile(node),
		fmt.Sprint(nodeMeta(node, basetypes.MetaVisibility)), fmt.Sprint(nodeMeta(node, basetypes.MetaIsStatic)),
		fmt.Sprint(nodeMeta(node, basetypes.MetaIsConstructor)), fmt.Sprint(nodeMeta(node, basetypes.MetaIsExported)),
		basetypes.AccessBoundaryFingerprint(node),
		fmt.Sprint(nodeMeta(node, basetypes.MetaFriendOwners)),
	}, "\x00")
}

// Owner returns the scoped declaration owner identity.
func Owner(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if node.TypeName != "" {
		return strings.Join([]string{node.UnitID, node.PkgName, node.TypeName}, "::")
	}
	owner, _ := nodeMeta(node, basetypes.MetaReceiver).(string)
	return strings.TrimSpace(owner)
}

// Package returns the normalized package access identity.
func Package(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if node.UnitID != "" {
		return node.UnitID
	}
	if node.Language == basetypes.LanguageGo && node.FilePath != "" {
		file := normalizePath(node.FilePath)
		if index := strings.LastIndex(file, "/"); index >= 0 {
			file = file[:index]
		}
		return strings.Join([]string{node.WorkspaceID, node.RepoPrefix, file}, "::")
	}
	return strings.Join([]string{node.WorkspaceID, node.RepoPrefix, node.PkgName}, "::")
}

// InternalUnit returns the normalized project or assembly identity.
func InternalUnit(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if node.ProjectID != "" {
		return strings.Join([]string{node.WorkspaceID, node.RepoPrefix, node.ProjectID}, "::")
	}
	if node.UnitID != "" {
		return node.UnitID
	}
	return node.ScopeID
}

// Module returns the normalized module identity.
func Module(node *basetypes.Node) string {
	if node != nil && node.UnitID != "" {
		return node.UnitID
	}
	return InternalUnit(node)
}

// accessFacts maps declaration modifiers to independent boundaries.
func accessFacts(node *basetypes.Node, visibility string) (string, []basetypes.AccessBoundaryFact) {
	boundaries := explicitBoundaries(node)
	if boundaryCapturesVisibility(visibility, boundaries) {
		visibility = basetypes.VisibilityPublic
	}
	return visibility, boundaries
}

func boundaryCapturesVisibility(visibility string, boundaries []basetypes.AccessBoundaryFact) bool {
	if visibility != basetypes.VisibilityPackage && visibility != basetypes.VisibilityInternal && visibility != basetypes.VisibilityPrivate {
		return false
	}
	for _, boundary := range boundaries {
		if boundary.Origin == basetypes.AccessBoundaryOriginDeclaration {
			return true
		}
	}
	return false
}

// explicitBoundaries reads indexer-resolved access boundaries.
func explicitBoundaries(node *basetypes.Node) []basetypes.AccessBoundaryFact {
	boundaries := basetypes.AccessBoundaries(node)
	for index := range boundaries {
		if boundaries[index].Scope == basetypes.AccessScopeDirectorySubtree {
			if root, err := basetypes.NormalizeAccessBoundaryRoot(boundaries[index].Root); err == nil {
				boundaries[index].Root = root
			}
		}
	}
	return boundaries
}

// constructorFact returns an explicit or safely inferred constructor fact.
func constructorFact(node *basetypes.Node) OptionalBool {
	fact := optionalNodeBool(node, basetypes.MetaIsConstructor)
	if fact.Known || node == nil || node.Kind != basetypes.KindMethod {
		return fact
	}
	switch node.Language {
	case basetypes.LanguageJava, basetypes.LanguageCSharp, basetypes.LanguageJavaScript,
		basetypes.LanguageTypeScript, basetypes.LanguagePHP, basetypes.LanguageCpp:
		return OptionalBool{Known: true}
	default:
		return fact
	}
}

// optionalNodeBool preserves absent boolean metadata.
func optionalNodeBool(node *basetypes.Node, key string) OptionalBool {
	value, ok := nodeMeta(node, key).(bool)
	return OptionalBool{Value: value, Known: ok}
}

// optionalEdgeBool preserves absent boolean metadata.
func optionalEdgeBool(edge *basetypes.Edge, key string) OptionalBool {
	value, ok := edgeMeta(edge, key).(bool)
	return OptionalBool{Value: value, Known: ok}
}

// stringSliceMeta decodes typed and serialized string slices.
func stringSliceMeta(node *basetypes.Node, key string) []string {
	switch values := nodeMeta(node, key).(type) {
	case []string:
		return append([]string(nil), values...)
	case []any:
		result := make([]string, 0, len(values))
		for _, value := range values {
			if text, ok := value.(string); ok {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}

// nodeMeta safely reads node metadata.
func nodeMeta(node *basetypes.Node, key string) any {
	if node == nil || node.Meta == nil {
		return nil
	}
	return node.Meta[key]
}

// edgeMeta safely reads edge metadata.
func edgeMeta(edge *basetypes.Edge, key string) any {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	return edge.Meta[key]
}

// nodeLanguage safely returns a node language.
func nodeLanguage(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.Language
}

// nodeFile safely returns a node file path.
func nodeFile(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.FilePath
}

// normalizePath normalizes logical graph paths.
func normalizePath(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
}

// MergeReasons returns stable unique policy reasons from typed or JSON-shaped values.
func MergeReasons(values ...any) []string {
	result := make([]string, 0)
	seen := make(map[string]struct{})
	appendReason := func(reason string) {
		if reason == "" {
			return
		}
		if _, exists := seen[reason]; exists {
			return
		}
		seen[reason] = struct{}{}
		result = append(result, reason)
	}
	for _, value := range values {
		switch reasons := value.(type) {
		case []string:
			for _, reason := range reasons {
				appendReason(reason)
			}
		case []any:
			for _, reason := range reasons {
				if text, ok := reason.(string); ok {
					appendReason(text)
				}
			}
		}
	}
	return result
}

// MetadataCount decodes an in-memory or JSON-shaped policy count.
func MetadataCount(value any) int {
	switch count := value.(type) {
	case int:
		return count
	case int64:
		return int(count)
	case float64:
		return int(count)
	default:
		return 0
	}
}
