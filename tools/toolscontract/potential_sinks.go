package toolscontract

import "github.com/winezer0/parser/basetypes"

// PotentialSinkInfo describes an unresolved call edge that matches a sink rule.
type PotentialSinkInfo struct {
	Edge         EdgeInfo                      `json:"edge"`
	ImportPath   string                        `json:"import_path,omitempty"`
	ImportedName string                        `json:"imported_name,omitempty"`
	CallName     string                        `json:"call_name,omitempty"`
	Confidence   float64                       `json:"confidence"`
	Reason       string                        `json:"reason,omitempty"`
	Candidates   []basetypes.CandidateEvidence `json:"candidates,omitempty"`
}

// PotentialSinkFinding keeps one potential sink boundary and its confirmed path prefix together.
type PotentialSinkFinding struct {
	Sink PotentialSinkInfo `json:"sink"`
	Path GraphPath         `json:"path"`
}
