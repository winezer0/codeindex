package callablepolicy

import (
	"fmt"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// FactsFromNode converts indexed declaration facts into the policy model.
func FactsFromNode(node, owner *basetypes.Node) CallableFacts {
	visibility, _ := nodeMeta(node, basetypes.MetaVisibility).(string)
	visibility, boundaries := accessFacts(node, visibility)
	facts := CallableFacts{
		Language: nodeLanguage(node), Visibility: visibility, Owner: Owner(node), Package: Package(node),
		Unit: InternalUnit(node), Module: Module(node), File: normalizePath(nodeFile(node)),
		Static: optionalNodeBool(node, basetypes.MetaIsStatic), Constructor: constructorFact(node),
		ExplicitExport: optionalNodeBool(node, basetypes.MetaIsExported), AccessBoundaries: boundaries,
	}
	if owner != nil {
		facts.FriendOwners = stringSliceMeta(owner, basetypes.MetaFriendOwners)
	}
	return facts
}

// ContextFromNodes converts caller and callsite facts into the policy model.
func ContextFromNodes(edge *basetypes.Edge, caller *basetypes.Node, language string, subtype OptionalBool) CallContext {
	return CallContext{
		Language: language, CallerOwner: Owner(caller), CallerPackage: Package(caller),
		CallerUnit: InternalUnit(caller), CallerModule: Module(caller), CallerFile: normalizePath(nodeFile(caller)),
		CallerProject: InternalUnit(caller), StaticDispatch: optionalEdgeBool(edge, basetypes.MetaIsStaticAccess),
		Constructor: optionalEdgeBool(edge, basetypes.MetaIsConstructor), CallerSubtype: subtype,
	}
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
		language, Owner(caller), Package(caller), InternalUnit(caller), Module(caller), nodeFile(caller),
		DeclarationCacheKey(candidate),
		fmt.Sprint(edgeMeta(edge, basetypes.MetaIsStaticAccess)), fmt.Sprint(edgeMeta(edge, basetypes.MetaIsConstructor)),
		fmt.Sprint(subtype.Known), fmt.Sprint(subtype.Value),
	}, "\x00")
}

// DeclarationCacheKey returns every declaration fact that can affect policy evaluation.
func DeclarationCacheKey(node *basetypes.Node) string {
	return strings.Join([]string{
		nodeLanguage(node), Owner(node), Package(node), InternalUnit(node), Module(node), nodeFile(node),
		fmt.Sprint(nodeMeta(node, basetypes.MetaVisibility)), fmt.Sprint(nodeMeta(node, basetypes.MetaIsStatic)),
		fmt.Sprint(nodeMeta(node, basetypes.MetaIsConstructor)), fmt.Sprint(nodeMeta(node, basetypes.MetaIsExported)),
		fmt.Sprint(nodeMeta(node, basetypes.MetaAccessScope)), fmt.Sprint(nodeMeta(node, basetypes.MetaAccessRoot)),
		fmt.Sprint(nodeMeta(node, basetypes.MetaAccessID)), fmt.Sprint(nodeMeta(node, basetypes.MetaFriendUnits)),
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
func accessFacts(node *basetypes.Node, visibility string) (string, []AccessBoundary) {
	boundaries := explicitBoundaries(node)
	if boundary, ok := declarationBoundary(node, visibility); ok && !containsBoundary(boundaries, boundary) {
		boundaries = append(boundaries, boundary)
	}
	if len(boundaries) > 0 && boundaryCapturesVisibility(node, visibility, boundaries) {
		visibility = basetypes.VisibilityPublic
	}
	return visibility, boundaries
}

func declarationBoundary(node *basetypes.Node, visibility string) (AccessBoundary, bool) {
	if node == nil {
		return AccessBoundary{}, false
	}
	switch visibility {
	case basetypes.VisibilityPackage:
		return AccessBoundary{Scope: basetypes.AccessScopePackage, Identity: Package(node)}, true
	case basetypes.VisibilityInternal:
		return AccessBoundary{Scope: basetypes.AccessScopeProject, Identity: InternalUnit(node), FriendIdentities: stringSliceMeta(node, basetypes.MetaFriendUnits)}, true
	case basetypes.VisibilityPrivate:
		scope := normalizedPrivateScope(node)
		if scope == "" {
			return AccessBoundary{}, false
		}
		identity := normalizePath(nodeFile(node))
		if scope == basetypes.AccessScopePackage {
			identity = Package(node)
		}
		return AccessBoundary{Scope: scope, Identity: identity}, true
	default:
		return AccessBoundary{}, false
	}
}

func normalizedPrivateScope(node *basetypes.Node) string {
	if node.Language == basetypes.LanguageGo {
		return basetypes.AccessScopePackage
	}
	if Owner(node) != "" {
		return ""
	}
	switch node.Language {
	case basetypes.LanguageC, basetypes.LanguageCpp, basetypes.LanguageKotlin:
		return basetypes.AccessScopeFile
	default:
		return ""
	}
}

func containsBoundary(boundaries []AccessBoundary, target AccessBoundary) bool {
	for _, boundary := range boundaries {
		if boundary.Scope == target.Scope && boundary.Root == target.Root && boundary.Identity == target.Identity {
			return true
		}
	}
	return false
}

func boundaryCapturesVisibility(node *basetypes.Node, visibility string, boundaries []AccessBoundary) bool {
	if visibility == basetypes.VisibilityPackage || visibility == basetypes.VisibilityInternal {
		return true
	}
	if visibility != basetypes.VisibilityPrivate {
		return false
	}
	return normalizedPrivateScope(node) != "" || (node != nil && node.Language == basetypes.LanguageRust && len(boundaries) > 0)
}

// explicitBoundaries reads an indexer-provided access boundary.
func explicitBoundaries(node *basetypes.Node) []AccessBoundary {
	scope, _ := nodeMeta(node, basetypes.MetaAccessScope).(string)
	if scope == "" {
		return nil
	}
	root, _ := nodeMeta(node, basetypes.MetaAccessRoot).(string)
	identity, _ := nodeMeta(node, basetypes.MetaAccessID).(string)
	return []AccessBoundary{{Scope: scope, Root: normalizePath(root), Identity: identity,
		FriendIdentities: stringSliceMeta(node, basetypes.MetaFriendUnits)}}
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
