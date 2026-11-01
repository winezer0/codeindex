package importbinding

import "github.com/winezer0/parser/basetypes"

const maxReExportStates = 128

// ReExportEntry describes one authoritative export hop or direct declaration.
type ReExportEntry struct {
	TargetFileID string
	TargetName   string
	Candidate    *basetypes.Node
	Unresolved   bool
}

// ReExportIndex exposes export hops selected by the caller's persisted identity authority.
type ReExportIndex interface {
	ReExportEntries(fileID, name string) []ReExportEntry
}

type reExportState struct{ file, name string }

// ResolveReExport resolves one unique declaration through a bounded identity-preserving traversal.
func ResolveReExport(fileID, name string, index ReExportIndex) *basetypes.Node {
	if fileID == "" || name == "" || index == nil {
		return nil
	}
	queue := []reExportState{{fileID, name}}
	visited := make(map[reExportState]bool)
	candidates := make(map[string]*basetypes.Node)
	for len(queue) > 0 {
		state := queue[0]
		queue = queue[1:]
		if visited[state] {
			continue
		}
		if len(visited) >= maxReExportStates {
			return nil
		}
		visited[state] = true
		entries := index.ReExportEntries(state.file, state.name)
		if len(entries) == 0 {
			return nil
		}
		for _, entry := range entries {
			if entry.Unresolved {
				return nil
			}
			if entry.Candidate != nil && entry.Candidate.ID != "" {
				candidates[entry.Candidate.ID] = entry.Candidate
				continue
			}
			if entry.TargetFileID == "" {
				continue
			}
			targetName := entry.TargetName
			if targetName == "" {
				targetName = state.name
			}
			queue = append(queue, reExportState{entry.TargetFileID, targetName})
			if len(queue) > maxReExportStates {
				return nil
			}
		}
	}
	if len(candidates) != 1 {
		return nil
	}
	for _, candidate := range candidates {
		return candidate
	}
	return nil
}
