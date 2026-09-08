package calltarget

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/parser/basetypes"
)

// callablePolicyDecision adapts graph facts to the callable policy model.
func callablePolicyDecision(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node, language string) callablepolicy.Decision {
	caller := callerForPolicy(ctx, edge)
	call := callablePolicyCallContext(ctx, edge, caller, candidate, language)
	decision := callablepolicy.Evaluate(call, callablePolicyFacts(candidate))
	container := methodOwnerTypeNode(ctx, candidate)
	if container == nil || container.ID == candidate.ID {
		return decision
	}
	return mergeCallablePolicyDecisions(decision, callablepolicy.Evaluate(call, callablePolicyFacts(container)))
}

// callablePolicyCallContext builds normalized caller facts once for a candidate chain.
func callablePolicyCallContext(ctx *ResolverContext, edge *basetypes.Edge, caller, candidate *basetypes.Node, language string) callablepolicy.CallContext {
	return callablepolicy.CallContext{
		Language: language, CallerOwner: callableOwner(caller), CallerPackage: callablePackage(caller),
		CallerUnit: callableInternalUnit(caller), CallerModule: callableModule(caller),
		CallerFile: canonicalGraphPath(nodeFilePath(caller)), CallerProject: callableInternalUnit(caller),
		StaticDispatch: edgeOptionalBool(edge, basetypes.MetaIsStaticAccess), Constructor: edgeOptionalBool(edge, basetypes.MetaIsConstructor),
		CallerSubtype: callerSubtypeFact(ctx, caller, candidate),
	}
}

// callablePolicyFacts adapts one declaration or container node.
func callablePolicyFacts(candidate *basetypes.Node) callablepolicy.CallableFacts {
	visibility, _ := candidate.Meta[basetypes.MetaVisibility].(string)
	visibility, accessBoundaries := callableAccessFacts(candidate, visibility)
	return callablepolicy.CallableFacts{
		Language:         candidate.Language,
		Visibility:       visibility,
		Owner:            callableOwner(candidate),
		Package:          callablePackage(candidate),
		Unit:             callableInternalUnit(candidate),
		Module:           callableModule(candidate),
		File:             canonicalGraphPath(candidate.FilePath),
		Static:           callableStaticFact(candidate),
		Constructor:      callableConstructorFact(candidate),
		ExplicitExport:   callableExportFact(candidate),
		AccessBoundaries: accessBoundaries,
	}
}

// mergeCallablePolicyDecisions preserves rejection priority across a container chain.
func mergeCallablePolicyDecisions(left, right callablepolicy.Decision) callablepolicy.Decision {
	if left.Compatibility == callablepolicy.Rejected {
		return left
	}
	if right.Compatibility == callablepolicy.Rejected || left.Compatibility == callablepolicy.Compatible {
		return right
	}
	return left
}

// callableAccessFacts maps language declarations and container metadata to common boundaries.
func callableAccessFacts(node *basetypes.Node, visibility string) (string, []callablepolicy.AccessBoundary) {
	boundaries := explicitAccessBoundaries(node)
	owner := callableOwner(node)
	if node != nil && owner == "" && (node.Language == basetypes.LanguageJavaScript || node.Language == basetypes.LanguageTypeScript) {
		exported := callableExportFact(node)
		if exported.Known && !exported.Value {
			boundaries = append(boundaries, callablepolicy.AccessBoundary{Scope: basetypes.AccessScopeModule, Identity: callableModule(node)})
		}
	}
	switch visibility {
	case basetypes.VisibilityPackage:
		boundaries = append(boundaries, callablepolicy.AccessBoundary{Scope: basetypes.AccessScopePackage, Identity: callablePackage(node)})
		visibility = basetypes.VisibilityPublic
	case basetypes.VisibilityInternal:
		boundaries = append(boundaries, callablepolicy.AccessBoundary{Scope: basetypes.AccessScopeProject, Identity: callableInternalUnit(node)})
		visibility = basetypes.VisibilityPublic
	case basetypes.VisibilityPrivate:
		scope := privateDeclarationAccessScope(node, owner)
		if scope != "" {
			identity := nodeFilePath(node)
			if scope == basetypes.AccessScopePackage {
				identity = callablePackage(node)
			}
			boundaries = append(boundaries, callablepolicy.AccessBoundary{Scope: scope, Identity: canonicalGraphPath(identity)})
			visibility = basetypes.VisibilityPublic
		}
	}
	return visibility, boundaries
}

// explicitAccessBoundaries reads a container boundary persisted on the node.
func explicitAccessBoundaries(node *basetypes.Node) []callablepolicy.AccessBoundary {
	if node == nil || node.Meta == nil {
		return nil
	}
	scope, _ := node.Meta[basetypes.MetaAccessScope].(string)
	if scope == "" {
		return nil
	}
	root, _ := node.Meta[basetypes.MetaAccessRoot].(string)
	identity, _ := node.Meta[basetypes.MetaAccessID].(string)
	return []callablepolicy.AccessBoundary{{Scope: scope, Root: canonicalGraphPath(root), Identity: identity}}
}

// privateDeclarationAccessScope returns a non-owner private boundary when applicable.
func privateDeclarationAccessScope(node *basetypes.Node, owner string) string {
	if node == nil || owner != "" {
		return ""
	}
	switch node.Language {
	case basetypes.LanguageGo:
		return basetypes.AccessScopePackage
	case basetypes.LanguageC, basetypes.LanguageCpp, basetypes.LanguageKotlin:
		return basetypes.AccessScopeFile
	default:
		return ""
	}
}

// callablePolicyAllowsResolution prevents unresolved constraints from becoming exact targets.
func callablePolicyAllowsResolution(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls || candidate == nil {
		return true
	}
	decision := callablePolicyDecision(ctx, edge, candidate, languageHint(edge, callerForPolicy(ctx, edge)))
	if decision.Compatibility == callablepolicy.Compatible {
		return true
	}
	if decision.Compatibility == callablepolicy.Indeterminate {
		annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, callablepolicy.MatchType, decision.Reason, "", candidate.Name)
	} else {
		if edge.Meta == nil {
			edge.Meta = make(map[string]any)
		}
		edge.Meta[basetypes.MetaResolverReason] = decision.Reason
	}
	return false
}

// callableConstructorFact returns an explicit or safely inferred constructor fact.
func callableConstructorFact(node *basetypes.Node) callablepolicy.OptionalBool {
	fact := nodeOptionalBool(node, basetypes.MetaIsConstructor)
	if fact.Known || node == nil || node.Kind != basetypes.KindMethod {
		return fact
	}
	switch node.Language {
	case basetypes.LanguageJava, basetypes.LanguageCSharp, basetypes.LanguageJavaScript,
		basetypes.LanguageTypeScript, basetypes.LanguagePHP,
		basetypes.LanguageCpp:
		return callablepolicy.OptionalBool{Known: true}
	default:
		return fact
	}
}

// callerSubtypeFact derives scoped subtype compatibility when graph facts permit it.
func callerSubtypeFact(ctx *ResolverContext, caller, candidate *basetypes.Node) callablepolicy.OptionalBool {
	if ctx != nil {
		callerOwnerNode := methodOwnerTypeNode(ctx, caller)
		candidateOwnerNode := methodOwnerTypeNode(ctx, candidate)
		if callerOwnerNode != nil && candidateOwnerNode != nil {
			return callablepolicy.OptionalBool{Known: true, Value: scopedTypePathContains(ctx, callerOwnerNode.ID, candidateOwnerNode.ID, make(map[string]bool))}
		}
	}
	callerOwner := simpleTypeName(callableOwner(caller))
	candidateOwner := simpleTypeName(callableOwner(candidate))
	if ctx == nil || callerOwner == "" || candidateOwner == "" {
		return callablepolicy.OptionalBool{}
	}
	return callablepolicy.OptionalBool{Known: true, Value: typeParentPathContains(ctx.typeParents, callerOwner, candidateOwner, make(map[string]bool))}
}

// typeParentPathContains checks the fallback simple-name inheritance graph.
func typeParentPathContains(parents map[string]map[string]struct{}, current, target string, seen map[string]bool) bool {
	if current == "" || seen[current] {
		return false
	}
	if current == target {
		return true
	}
	seen[current] = true
	for parent := range parents[current] {
		if typeParentPathContains(parents, parent, target, seen) {
			return true
		}
	}
	return false
}

// callableExportFact returns the declaration export fact.
func callableExportFact(node *basetypes.Node) callablepolicy.OptionalBool {
	return nodeOptionalBool(node, basetypes.MetaIsExported)
}

// callableStaticFact returns an explicit or safely inferred static fact.
func callableStaticFact(node *basetypes.Node) callablepolicy.OptionalBool {
	fact := nodeOptionalBool(node, basetypes.MetaIsStatic)
	if fact.Known || node == nil || node.Kind != basetypes.KindMethod {
		return fact
	}
	switch node.Language {
	case basetypes.LanguageJava, basetypes.LanguageCSharp, basetypes.LanguageJavaScript,
		basetypes.LanguageTypeScript, basetypes.LanguageKotlin, basetypes.LanguagePHP,
		basetypes.LanguageCpp:
		return callablepolicy.OptionalBool{Known: true}
	default:
		return fact
	}
}

// callablePolicyCacheKey includes every graph fact used by policy evaluation.
func callablePolicyCacheKey(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node, language string) string {
	caller := callerForPolicy(ctx, edge)
	return strings.Join([]string{
		language, callableOwner(caller), callablePackage(caller), callableInternalUnit(caller), callableModule(caller), nodeFilePath(caller),
		candidate.Language, callableOwner(candidate), callablePackage(candidate), callableInternalUnit(candidate), callableModule(candidate), nodeFilePath(candidate),
		fmt.Sprint(candidate.Meta[basetypes.MetaVisibility]),
		fmt.Sprint(candidate.Meta[basetypes.MetaIsStatic]),
		fmt.Sprint(candidate.Meta[basetypes.MetaIsConstructor]),
		fmt.Sprint(candidate.Meta[basetypes.MetaIsExported]),
		fmt.Sprint(candidate.Meta[basetypes.MetaAccessScope]),
		fmt.Sprint(candidate.Meta[basetypes.MetaAccessRoot]),
		fmt.Sprint(candidate.Meta[basetypes.MetaAccessID]),
		fmt.Sprint(edgeMetaValue(edge, basetypes.MetaIsStaticAccess)),
		fmt.Sprint(edgeMetaValue(edge, basetypes.MetaIsConstructor)),
	}, "\x00")
}

// callablePackage returns the normalized package boundary.
func callablePackage(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if node.UnitID != "" {
		return node.UnitID
	}
	if node.Language == basetypes.LanguageGo && node.FilePath != "" {
		path := canonicalGraphPath(node.FilePath)
		if index := strings.LastIndex(path, "/"); index >= 0 {
			path = path[:index]
		}
		return strings.Join([]string{node.WorkspaceID, node.RepoPrefix, path}, "::")
	}
	return strings.Join([]string{node.WorkspaceID, node.RepoPrefix, node.PkgName}, "::")
}

// callerForPolicy returns the call-site owner node.
func callerForPolicy(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	return ctx.nodeByID[edge.From]
}

// callableOwner returns a scoped callable owner identity.
func callableOwner(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if node.TypeName != "" {
		return strings.Join([]string{node.UnitID, node.PkgName, node.TypeName}, "::")
	}
	if owner, ok := node.Meta[basetypes.MetaReceiver].(string); ok {
		return strings.TrimSpace(owner)
	}
	return ""
}

// callableInternalUnit returns the project or assembly boundary.
func callableInternalUnit(node *basetypes.Node) string {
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

// callableModule returns the module boundary.
func callableModule(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if node.UnitID != "" {
		return node.UnitID
	}
	return callableInternalUnit(node)
}

// nodeFilePath safely returns a node file path.
func nodeFilePath(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.FilePath
}

// nodeOptionalBool preserves absent boolean metadata.
func nodeOptionalBool(node *basetypes.Node, key string) callablepolicy.OptionalBool {
	if node == nil || node.Meta == nil {
		return callablepolicy.OptionalBool{}
	}
	value, ok := node.Meta[key].(bool)
	return callablepolicy.OptionalBool{Value: value, Known: ok}
}

// edgeOptionalBool preserves absent boolean metadata.
func edgeOptionalBool(edge *basetypes.Edge, key string) callablepolicy.OptionalBool {
	value, ok := edgeMetaValue(edge, key).(bool)
	return callablepolicy.OptionalBool{Value: value, Known: ok}
}

// edgeMetaValue safely returns edge metadata.
func edgeMetaValue(edge *basetypes.Edge, key string) any {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	return edge.Meta[key]
}
