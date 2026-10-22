// Package callresolution decides call targets from read-only resolver facts.
package callresolution

import (
	"github.com/winezer0/parser/basetypes"
)

// NameMatch identifies the evidence boundary used by name resolution.
type NameMatch string

const (
	// MatchNone means no candidate facts were found.
	MatchNone NameMatch = ""
	// MatchImportedUnit means a unique candidate came from an imported unit.
	MatchImportedUnit NameMatch = "imported_unit"
	// MatchCurrentUnit means candidates came from the caller's code unit.
	MatchCurrentUnit NameMatch = "current_unit"
	// MatchGlobalName means only global name candidates were available.
	MatchGlobalName NameMatch = "global_name"
)

// NameBinding describes the import-unit facts needed by name resolution.
type NameBinding struct {
	TargetUnitID         string
	RequiresExplicitName bool
}

// NameIndex exposes the minimal read-only indexes needed for name resolution.
type NameIndex interface {
	BindingsFor(*basetypes.Node) []NameBinding
	NodesInUnit(unitID, name string) []*basetypes.Node
	NodesNamed(name string) []*basetypes.Node
}

// NameRequest contains one name-resolution query and its filtering policy.
type NameRequest struct {
	Target string
	Caller *basetypes.Node
	Index  NameIndex
	Filter func([]*basetypes.Node, NameMatch) []*basetypes.Node
}

// NameResult describes the strongest available name-resolution evidence.
type NameResult struct {
	Match      NameMatch
	Candidate  *basetypes.Node
	Candidates []*basetypes.Node
	UnitID     string
}

// ResolveName applies imported-unit, current-unit, and global-name precedence.
func ResolveName(request NameRequest) NameResult {
	if request.Target == "" || request.Index == nil {
		return NameResult{}
	}
	if result := resolveImportedUnit(request); result.Match != MatchNone {
		return result
	}
	if result := resolveCurrentUnit(request); result.Match != MatchNone {
		return result
	}
	candidates := applyFilter(request, request.Index.NodesNamed(request.Target), MatchGlobalName)
	if len(candidates) == 0 {
		return NameResult{}
	}
	return NameResult{Match: MatchGlobalName, Candidates: candidates}
}

// resolveImportedUnit preserves unique or ambiguous candidates from unnamed imported units.
func resolveImportedUnit(request NameRequest) NameResult {
	if request.Caller == nil {
		return NameResult{}
	}
	var candidates []*basetypes.Node
	for _, binding := range request.Index.BindingsFor(request.Caller) {
		if binding.RequiresExplicitName {
			continue
		}
		if binding.TargetUnitID != "" {
			candidates = append(candidates, request.Index.NodesInUnit(binding.TargetUnitID, request.Target)...)
		}
	}
	candidates = applyFilter(request, candidates, MatchImportedUnit)
	if candidate := unique(candidates); candidate != nil {
		return NameResult{Match: MatchImportedUnit, Candidate: candidate, Candidates: candidates, UnitID: candidate.UnitID}
	}
	if len(candidates) > 0 {
		return NameResult{Match: MatchImportedUnit, Candidates: candidates}
	}
	return NameResult{}
}

// resolveCurrentUnit returns unique or ambiguous caller-unit evidence.
func resolveCurrentUnit(request NameRequest) NameResult {
	if request.Caller == nil || request.Caller.UnitID == "" {
		return NameResult{}
	}
	candidates := applyFilter(request, request.Index.NodesInUnit(request.Caller.UnitID, request.Target), MatchCurrentUnit)
	if len(candidates) == 0 {
		return NameResult{}
	}
	return NameResult{Match: MatchCurrentUnit, Candidate: unique(candidates), Candidates: candidates, UnitID: request.Caller.UnitID}
}

// applyFilter applies the caller-owned policy without exposing resolver state.
func applyFilter(request NameRequest, candidates []*basetypes.Node, match NameMatch) []*basetypes.Node {
	candidates = append([]*basetypes.Node(nil), candidates...)
	if request.Filter != nil {
		return request.Filter(candidates, match)
	}
	return candidates
}

// unique returns the only non-nil candidate.
func unique(candidates []*basetypes.Node) *basetypes.Node {
	var result *basetypes.Node
	for _, candidate := range candidates {
		if candidate == nil {
			continue
		}
		if result != nil && result.ID != candidate.ID {
			return nil
		}
		result = candidate
	}
	return result
}
