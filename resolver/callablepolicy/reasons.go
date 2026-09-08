package callablepolicy

const (
	// MatchType identifies callable-policy candidate evidence.
	MatchType = "callable_policy"

	ReasonModuleExportConflict        = "module_export_conflict"
	ReasonModuleExportContextUnknown  = "module_export_context_unknown"
	ReasonStaticDispatchConflict      = "static_dispatch_conflict"
	ReasonConstructorConflict         = "constructor_conflict"
	ReasonModuleVisibilityAdvisory    = "module_visibility_advisory"
	ReasonPrivateOwnerConflict        = "private_owner_conflict"
	ReasonFileVisibilityConflict      = "file_visibility_conflict"
	ReasonPackageVisibilityConflict   = "package_visibility_conflict"
	ReasonInternalVisibilityConflict  = "internal_visibility_conflict"
	ReasonProtectedVisibilityConflict = "protected_visibility_conflict"
	ReasonProtectedContextUnknown     = "protected_context_unknown"
	ReasonVisibilityPolicyUnknown     = "visibility_policy_unknown"
	ReasonVisibilityContextUnknown    = "visibility_context_unknown"
	ReasonContainerAccessConflict     = "container_access_conflict"
	ReasonContainerAccessUnknown      = "container_access_unknown"
)

// IsRejectedReason reports whether reason represents a proven policy conflict.
func IsRejectedReason(reason string) bool {
	switch reason {
	case ReasonModuleExportConflict, ReasonStaticDispatchConflict, ReasonConstructorConflict,
		ReasonPrivateOwnerConflict, ReasonFileVisibilityConflict, ReasonPackageVisibilityConflict,
		ReasonInternalVisibilityConflict, ReasonProtectedVisibilityConflict, ReasonContainerAccessConflict:
		return true
	default:
		return false
	}
}
