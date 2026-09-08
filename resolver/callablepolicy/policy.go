package callablepolicy

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// Evaluate applies conservative language policy to one callable candidate.
func Evaluate(call CallContext, candidate CallableFacts) Decision {
	decisions := []Decision{
		evaluateDispatch(call, candidate),
		evaluateExport(call, candidate),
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
	result := Decision{Compatibility: Compatible}
	for _, boundary := range candidate.AccessBoundaries {
		decision := evaluateAccessBoundary(call, boundary)
		if decision.Compatibility == Rejected {
			return decision
		}
		if decision.Compatibility == Indeterminate {
			result = decision
		}
	}
	return result
}

// evaluateAccessBoundary checks one normalized access boundary.
func evaluateAccessBoundary(call CallContext, boundary AccessBoundary) Decision {
	switch boundary.Scope {
	case "", basetypes.AccessScopeUnrestricted:
		return Decision{Compatibility: Compatible}
	case basetypes.AccessScopeFile:
		return accessBoundaryMatch(call.CallerFile, boundary)
	case basetypes.AccessScopePackage:
		return accessBoundaryMatch(call.CallerPackage, boundary)
	case basetypes.AccessScopeModule:
		return accessBoundaryMatch(call.CallerModule, boundary)
	case basetypes.AccessScopeProject:
		return accessBoundaryMatch(call.CallerProject, boundary)
	case basetypes.AccessScopeDirectorySubtree:
		if call.CallerProject == "" || boundary.Identity == "" || call.CallerFile == "" || boundary.Root == "" {
			return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
		}
		if call.CallerProject != boundary.Identity || !pathWithinRoot(call.CallerFile, boundary.Root) {
			return Decision{Compatibility: Rejected, Reason: ReasonContainerAccessConflict}
		}
		return Decision{Compatibility: Compatible}
	default:
		return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
	}
}

// accessBoundaryMatch compares an identity-based boundary.
func accessBoundaryMatch(caller string, boundary AccessBoundary) Decision {
	if caller == "" || boundary.Identity == "" {
		return Decision{Compatibility: Indeterminate, Reason: ReasonContainerAccessUnknown}
	}
	if caller == boundary.Identity {
		return Decision{Compatibility: Compatible}
	}
	for _, friend := range boundary.FriendIdentities {
		if caller == friend {
			return Decision{Compatibility: Compatible}
		}
	}
	return Decision{Compatibility: Rejected, Reason: ReasonContainerAccessConflict}
}

// pathWithinRoot checks slash-delimited path ancestry without prefix collisions.
func pathWithinRoot(filePath, root string) bool {
	filePath = strings.Trim(strings.ReplaceAll(filePath, "\\", "/"), "/")
	root = strings.Trim(strings.ReplaceAll(root, "\\", "/"), "/")
	return root == "." || filePath == root || strings.HasPrefix(filePath, root+"/")
}

// evaluateExport checks module export compatibility.
func evaluateExport(call CallContext, candidate CallableFacts) Decision {
	language := normalizedLanguage(candidate.Language, call.Language)
	if language != basetypes.LanguageJavaScript && language != basetypes.LanguageTypeScript {
		return Decision{Compatibility: Compatible}
	}
	if candidate.Owner != "" || !candidate.ExplicitExport.Known || candidate.ExplicitExport.Value {
		return Decision{Compatibility: Compatible}
	}
	if call.CallerFile != "" && candidate.File != "" && call.CallerFile == candidate.File {
		return Decision{Compatibility: Compatible}
	}
	if call.CallerModule != "" && candidate.Module != "" && call.CallerModule != candidate.Module {
		return Decision{Compatibility: Rejected, Reason: ReasonModuleExportConflict}
	}
	return Decision{Compatibility: Indeterminate, Reason: ReasonModuleExportContextUnknown}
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
		if (language == basetypes.LanguageC || language == basetypes.LanguageCpp) && candidate.Owner == "" {
			return sameBoundary(call.CallerFile, candidate.File, ReasonFileVisibilityConflict)
		}
		if language == basetypes.LanguageRust {
			return Decision{Compatibility: Compatible, Reason: ReasonModuleVisibilityAdvisory}
		}
		if language == basetypes.LanguageKotlin && candidate.Owner == "" {
			return sameBoundary(call.CallerFile, candidate.File, ReasonFileVisibilityConflict)
		}
		return sameBoundary(call.CallerOwner, candidate.Owner, ReasonPrivateOwnerConflict)
	case basetypes.VisibilityPackage:
		return sameBoundary(call.CallerPackage, candidate.Package, ReasonPackageVisibilityConflict)
	case basetypes.VisibilityInternal:
		return sameBoundary(call.CallerUnit, candidate.Unit, ReasonInternalVisibilityConflict)
	case basetypes.VisibilityProtected:
		return evaluateProtected(call, candidate)
	case basetypes.VisibilityProtectedInternal:
		protected := evaluateProtected(call, candidate)
		internal := sameBoundary(call.CallerUnit, candidate.Unit, ReasonInternalVisibilityConflict)
		return combineAlternative(protected, internal)
	case basetypes.VisibilityPrivateProtected:
		protected := evaluateProtected(call, candidate)
		internal := sameBoundary(call.CallerUnit, candidate.Unit, ReasonInternalVisibilityConflict)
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
