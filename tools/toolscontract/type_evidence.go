package toolscontract

import "github.com/winezer0/parser/basetypes"

// NodeTypeEvidenceRequest selects every applicable type slot on one exact node.
type NodeTypeEvidenceRequest struct {
	SourceID                 string                `json:"source_id"`
	Mode                     TypeEvidenceQueryMode `json:"mode,omitempty"`
	ExpectedSnapshotIdentity string                `json:"expected_snapshot_identity,omitempty"`
}

// TypeEvidenceView preserves the role and return position of one nonempty resolution.
type TypeEvidenceView struct {
	Role           basetypes.TypeCandidateRole `json:"role"`
	ReturnPosition int                         `json:"return_position,omitempty"`
	Result         TypeResolutionResult        `json:"result"`
}

// NodeTypeEvidenceResult binds all selected slots to one complete query snapshot.
type NodeTypeEvidenceResult struct {
	SnapshotIdentity string             `json:"snapshot_identity"`
	Views            []TypeEvidenceView `json:"views"`
}
