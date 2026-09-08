package callablepolicy

const (
	// MatchType identifies callable-policy candidate evidence.
	MatchType = "callable_policy"

	ReasonStaticDispatchConflict      = "static_dispatch_conflict"
	ReasonConstructorConflict         = "constructor_conflict"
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
