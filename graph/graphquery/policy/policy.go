// Package policy owns profile-to-edge policy defaults for graph queries.
package policy

import "github.com/winezer0/parser/basetypes"

// Selection contains the canonical defaults associated with one flow profile.
type Selection struct {
	AllowedKinds          []basetypes.EdgeKind
	IncludeRouteHandlers  bool
	IncludeMethodDispatch bool
}

// ForProfile returns the canonical edge and projection defaults for a profile.
func ForProfile(profile basetypes.FlowProfile) Selection {
	selection := Selection{}
	if profile != "" {
		selection.AllowedKinds = basetypes.FlowKinds(profile)
	}
	if profile == basetypes.FlowCall || profile == basetypes.FlowGraph || profile == basetypes.FlowTaint {
		selection.IncludeRouteHandlers = true
		selection.IncludeMethodDispatch = true
	}
	return selection
}
