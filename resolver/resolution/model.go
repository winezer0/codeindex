// Package resolution owns the runtime request and decision contract shared by resolver passes.
package resolution

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Scope identifies the analysis boundary used for candidate filtering.
type Scope struct {
	WorkspaceID string
	RepoPrefix  string
	ProjectID   string
	ScopeID     string
	PackageName string
}

// ReceiverConstraint records typed receiver evidence without interpreting language-specific method sets.
type ReceiverConstraint struct {
	TypeName string
	Evidence string
	Static   bool
}

// CallShape records call-site constraints used by candidate providers.
type CallShape struct {
	Kind     basetypes.NodeKind
	ArgCount *basetypes.ArityRange
}

// Request is the runtime-only input to candidate providers and adjudicators.
type Request struct {
	Edge    *basetypes.Edge
	Caller  *basetypes.Node
	Target  basetypes.ToNode
	Binding *graph_store.ImportBinding
	// BindingTargetID is the runtime-only canonical file target for local imports.
	BindingTargetID string
	Receiver        ReceiverConstraint
	Scope           Scope
	Call            CallShape
}

// Candidate carries one canonical target and the evidence that admitted it.
type Candidate struct {
	Node         *basetypes.Node
	MatchType    string
	Reason       string
	ImportPath   string
	ImportedName string
}

// Decision is the single runtime output contract for resolved and unresolved candidate sets.
type Decision struct {
	State      basetypes.ResolutionState
	Target     *basetypes.Node
	Candidates []Candidate
	Evidence   basetypes.ResolutionEvidence
	Origin     string
	Reason     string
}
