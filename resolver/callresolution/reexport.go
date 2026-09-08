package callresolution

import "github.com/winezer0/parser/basetypes"

// ReExportEntry describes one matching re-export hop.
type ReExportEntry struct {
	TargetFileID string
	TargetName   string
	Candidate    *basetypes.Node
}

// ReExportIndex exposes matching re-export hops for one file and symbol.
type ReExportIndex interface {
	ReExportEntries(fileID, name string) []ReExportEntry
}

// ResolveReExport follows re-export hops and returns one globally unique candidate.
func ResolveReExport(fileID, name string, index ReExportIndex) *basetypes.Node {
	if fileID == "" || name == "" || index == nil {
		return nil
	}
	candidates := make(map[string]*basetypes.Node)
	collectReExports(fileID, name, index, make(map[string]struct{}), candidates)
	if len(candidates) != 1 {
		return nil
	}
	for _, candidate := range candidates {
		return candidate
	}
	return nil
}

// collectReExports traverses each target file once and de-duplicates candidate identities.
func collectReExports(fileID, name string, index ReExportIndex, visited map[string]struct{}, candidates map[string]*basetypes.Node) {
	if _, seen := visited[fileID]; seen {
		return
	}
	visited[fileID] = struct{}{}
	for _, entry := range index.ReExportEntries(fileID, name) {
		if entry.Candidate != nil && entry.Candidate.ID != "" {
			candidates[entry.Candidate.ID] = entry.Candidate
			continue
		}
		if entry.TargetFileID == "" {
			continue
		}
		targetName := entry.TargetName
		if targetName == "" {
			targetName = name
		}
		collectReExports(entry.TargetFileID, targetName, index, visited, candidates)
	}
}
