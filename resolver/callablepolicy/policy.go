package callablepolicy

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
)

// Evaluate applies conservative language policy to one callable candidate.
func Evaluate(call CallContext, candidate CallableFacts) Decision {
	decisions := []Decision{
		evaluateDispatch(call, candidate),
		evaluateAccess(call, candidate),
		evaluateVisibility(call, candidate),
	}
	result := Decision{Compatibility: Compatible}
	for _, decision := range decisions {
		if decision.Compatibility == Rejected {
			return decision
		}
		if decision.Compatibility == Indeterminate && result.Compatibility == Compatible {
			result = decision
		}
	}
	return result
}

// evaluateAccess requires every declaration and container boundary to match.
func evaluateAccess(call CallContext, candidate CallableFacts) Decision {
	stateUnknown := candidate.AccessScopeState == basetypes.AccessScopeStateUnknown || candidate.AccessScopeState == basetypes.AccessScopeStateParsed || candidate.AccessScopeState == basetypes.AccessScopeStateIncomplete
	if candidate.AccessScopeState != "" && candidate.AccessScopeState != basetypes.AccessScopeStateComplete && !stateUnknown {
		return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
	}
	result := Decision{Compatibility: Compatible}
	for _, boundary := range candidate.AccessScopes {
		decision := evaluateAccessScope(call, boundary)
		if decision.Compatibility == Rejected {
			return decision
		}
		if decision.Compatibility == Indeterminate {
			result = decision
		}
	}
	if stateUnknown && result.Compatibility == Compatible {
		return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
	}
	return result
}

// evaluateAccessScope checks one normalized access scope.
func evaluateAccessScope(call CallContext, boundary basetypes.AccessScopeFact) Decision {
	switch boundary.Scope {
	case basetypes.AccessScopeUnrestricted:
		return Decision{Compatibility: Compatible}
	case "", basetypes.AccessScopeInvalid:
		return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
	case basetypes.AccessScopeFile:
		return accessScopeMatch(call.CallerFile, boundary)
	case basetypes.AccessScopePackage:
		return accessScopeMatch(call.CallerPackage, boundary)
	case basetypes.AccessScopeModule:
		return accessScopeMatch(call.CallerModule, boundary)
	case basetypes.AccessScopeProject:
		return accessScopeMatch(call.CallerProject, boundary)
	case basetypes.AccessScopeCompilationModule:
		return accessScopeMatch(call.CallerCompilationModule, boundary)
	case basetypes.AccessScopeAssembly:
		return accessScopeMatch(call.CallerAssembly, boundary)
	case basetypes.AccessScopeCrate:
		return accessScopeMatch(call.CallerCrate, boundary)
	case basetypes.AccessScopeDirectorySubtree:
		if call.CallerProject == "" || boundary.Identity == "" || call.CallerFile == "" || boundary.Root == "" {
			return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
		}
		root, err := callable.NormalizeAccessScopeRoot(boundary.Root)
		file, fileErr := callable.NormalizeAccessScopeRoot(call.CallerFile)
		if err != nil || fileErr != nil || strings.HasPrefix(root, "@") {
			return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
		}
		// A Rust module may be declared by a file beside its child module directory.
		moduleFile := call.Language == basetypes.LanguageRust && file == root+".rs"
		if call.CallerProject != boundary.Identity || (!moduleFile && !pathWithinRoot(file, root)) {
			return Decision{Compatibility: Rejected, Reason: ReasonContainerAccessConflict}
		}
		return Decision{Compatibility: Compatible}
	default:
		return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
	}
}

// accessScopeMatch compares an identity-based boundary.
func accessScopeMatch(caller string, boundary basetypes.AccessScopeFact) Decision {
	if caller == "" || boundary.Identity == "" {
		return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
	}
	if caller == boundary.Identity {
		return Decision{Compatibility: Compatible}
	}
	for _, grant := range boundary.Grants {
		if caller == grant.Identity {
			return Decision{Compatibility: Compatible}
		}
	}
	return Decision{Compatibility: Rejected, Reason: ReasonContainerAccessConflict}
}

// pathWithinRoot checks slash-delimited path ancestry without prefix collisions.
func pathWithinRoot(filePath, root string) bool {
	if root == "." {
		return true
	}
	return filePath == root || strings.HasPrefix(filePath, root+"/")
}

// evaluateDispatch checks static and constructor dispatch compatibility.
func evaluateDispatch(call CallContext, candidate CallableFacts) Decision {
	if call.StaticDispatch.Known && candidate.Static.Known && call.StaticDispatch.Value != candidate.Static.Value {
		return Decision{Compatibility: Rejected, Reason: ReasonStaticDispatchConflict}
	}
	if call.Constructor.Known && candidate.Constructor.Known && call.Constructor.Value != candidate.Constructor.Value {
		return Decision{Compatibility: Rejected, Reason: ReasonConstructorConflict}
	}
	return Decision{Compatibility: Compatible}
}

// evaluateVisibility applies language-aware visibility constraints.
func evaluateVisibility(call CallContext, candidate CallableFacts) Decision {
	visibility := strings.ToLower(strings.TrimSpace(candidate.Visibility))
	if visibility == "" || visibility == basetypes.VisibilityPublic {
		return Decision{Compatibility: Compatible}
	}
	if normalizedLanguage(candidate.Language, call.Language) == basetypes.LanguagePython {
		return Decision{Compatibility: Compatible}
	}
	switch visibility {
	case basetypes.VisibilityPrivate:
		language := normalizedLanguage(candidate.Language, call.Language)
		if language == basetypes.LanguageCpp && candidate.Owner != "" {
			return cppPrivateAccess(call.CallerOwner, candidate.Owner, candidate.FriendOwners)
		}
		return sameBoundary(call.CallerOwner, candidate.Owner, ReasonPrivateOwnerConflict)
	case basetypes.VisibilityPackage, basetypes.VisibilityInternal:
		return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
	case basetypes.VisibilityProtected:
		return evaluateProtected(call, candidate)
	case basetypes.VisibilityProtectedInternal:
		protected := evaluateProtected(call, candidate)
		internal := sameBoundary(call.CallerAssembly, candidate.Assembly, ReasonInternalVisibilityConflict)
		return combineAlternative(protected, internal)
	case basetypes.VisibilityPrivateProtected:
		protected := evaluateProtected(call, candidate)
		internal := sameBoundary(call.CallerAssembly, candidate.Assembly, ReasonInternalVisibilityConflict)
		return combineRequired(protected, internal)
	default:
		return Decision{Compatibility: Indeterminate, Reason: ReasonVisibilityPolicyUnknown}
	}
}

// cppPrivateAccess checks owning and explicitly friended C++ types.
func cppPrivateAccess(caller, owner string, friends []string) Decision {
	if caller == "" || owner == "" {
		return Decision{Compatibility: Indeterminate, Reason: ReasonVisibilityContextUnknown}
	}
	if caller == owner {
		return Decision{Compatibility: Compatible}
	}
	for _, friend := range friends {
		if strings.HasSuffix(caller, "::"+friend) || caller == friend {
			return Decision{Compatibility: Compatible}
		}
	}
	return Decision{Compatibility: Rejected, Reason: ReasonPrivateOwnerConflict}
}

// evaluateProtected checks owner, subtype, and Java package access.
func evaluateProtected(call CallContext, candidate CallableFacts) Decision {
	if call.CallerOwner != "" && candidate.Owner != "" && call.CallerOwner == candidate.Owner {
		return Decision{Compatibility: Compatible}
	}
	if normalizedLanguage(candidate.Language, call.Language) == basetypes.LanguageJava &&
		call.CallerPackage != "" && candidate.Package != "" && call.CallerPackage == candidate.Package {
		return Decision{Compatibility: Compatible}
	}
	if call.CallerSubtype.Known {
		if call.CallerSubtype.Value {
			return Decision{Compatibility: Compatible}
		}
		return Decision{Compatibility: Rejected, Reason: ReasonProtectedVisibilityConflict}
	}
	return Decision{Compatibility: Indeterminate, Reason: ReasonProtectedContextUnknown}
}

// combineAlternative combines constraints with OR semantics.
func combineAlternative(left, right Decision) Decision {
	if left.Compatibility == Compatible || right.Compatibility == Compatible {
		return Decision{Compatibility: Compatible}
	}
	if left.Compatibility == Rejected && right.Compatibility == Rejected {
		return left
	}
	return Decision{Compatibility: Indeterminate, Reason: ReasonProtectedContextUnknown}
}

// combineRequired combines constraints with AND semantics.
func combineRequired(left, right Decision) Decision {
	if left.Compatibility == Rejected {
		return left
	}
	if right.Compatibility == Rejected {
		return right
	}
	if left.Compatibility == Compatible && right.Compatibility == Compatible {
		return Decision{Compatibility: Compatible}
	}
	return Decision{Compatibility: Indeterminate, Reason: ReasonProtectedContextUnknown}
}

// sameBoundary compares a required caller and candidate boundary.
func sameBoundary(caller, candidate, conflictReason string) Decision {
	if caller == "" || candidate == "" {
		return Decision{Compatibility: Indeterminate, Reason: ReasonVisibilityContextUnknown}
	}
	if caller != candidate {
		return Decision{Compatibility: Rejected, Reason: conflictReason}
	}
	return Decision{Compatibility: Compatible}
}

// normalizedLanguage prefers declaration language over caller language.
func normalizedLanguage(candidate, caller string) string {
	if candidate != "" {
		return strings.ToLower(candidate)
	}
	return strings.ToLower(caller)
}
