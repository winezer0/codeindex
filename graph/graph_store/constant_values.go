package graph_store

import (
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// ErrConstantValueWriterUnavailable rejects composition without authoritative constant persistence.
var ErrConstantValueWriterUnavailable = errors.New("constant value replacement capability is unavailable")

const (
	constantScopeRequired        = "constant values: scope ID is required"
	constantInvalidNode          = "constant values: node %q must be a constant in scope %q and file %q"
	constantConflictingDuplicate = "constant values: conflicting values for node %q"
	constantFileMismatch         = "constant values: row file does not match replacement file"
)

// NormalizeConstantValues validates node ownership and deduplicates equal facts without modifying input.
func NormalizeConstantValues(scopeID string, rows []ConstantValueRow, nodes map[string]*basetypes.Node) ([]ConstantValueRow, error) {
	if scopeID == "" {
		return nil, fmt.Errorf(constantScopeRequired)
	}
	result := make([]ConstantValueRow, 0, len(rows))
	seen := make(map[string]ConstantValueRow, len(rows))
	for _, row := range rows {
		path, err := scope.NormalizeRepositoryPath(row.FilePath)
		if err != nil {
			return nil, err
		}
		node := nodes[row.NodeID]
		if node == nil || (node.Kind != basetypes.KindConstant && node.Kind != basetypes.KindEnumMember) || node.ScopeID != scopeID || node.FilePath != path || (row.ScopeID != "" && row.ScopeID != scopeID) || (row.WorkspaceID != "" && row.WorkspaceID != node.WorkspaceID) || (row.RepoPrefix != "" && row.RepoPrefix != node.RepoPrefix) {
			return nil, fmt.Errorf(constantInvalidNode, row.NodeID, scopeID, path)
		}
		row.ScopeID, row.WorkspaceID, row.RepoPrefix, row.FilePath = scopeID, node.WorkspaceID, node.RepoPrefix, path
		if old, ok := seen[row.NodeID]; ok {
			if old != row {
				return nil, fmt.Errorf(constantConflictingDuplicate, row.NodeID)
			}
			continue
		}
		seen[row.NodeID] = row
		result = append(result, row)
	}
	return result, nil
}

// ValidateConstantReplacementFile rejects facts outside the file being replaced.
func ValidateConstantReplacementFile(file string, rows []ConstantValueRow) error {
	for _, row := range rows {
		if row.FilePath != file {
			return fmt.Errorf(constantFileMismatch)
		}
	}
	return nil
}
