package callresolution

import "github.com/winezer0/parser/basetypes"

// ScopedImportRequest contains already-filtered unit and file candidates.
type ScopedImportRequest struct {
	UnitCandidates []*basetypes.Node
	FileCandidates []*basetypes.Node
}

// ResolveScopedImport selects a unique unit candidate before a unique file candidate.
func ResolveScopedImport(request ScopedImportRequest) *basetypes.Node {
	if candidate := uniqueCandidate(request.UnitCandidates); candidate != nil {
		return candidate
	}
	return uniqueCandidate(request.FileCandidates)
}

// ResolveImportedFiles selects one candidate shared by all uniquely matched import files.
func ResolveImportedFiles(files [][]*basetypes.Node) *basetypes.Node {
	var result *basetypes.Node
	for _, candidates := range files {
		candidate := uniqueCandidate(candidates)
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

// uniqueCandidate accepts exactly one non-nil candidate identity.
func uniqueCandidate(candidates []*basetypes.Node) *basetypes.Node {
	var result *basetypes.Node
	for _, candidate := range candidates {
		if candidate == nil {
			continue
		}
		if result != nil {
			return nil
		}
		result = candidate
	}
	return result
}
