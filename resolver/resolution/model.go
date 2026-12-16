// Package resolution owns the runtime request and decision contract shared by resolver passes.
package resolution

import (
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

// ImportConstraint records the import facts needed by call-target resolution.
type ImportConstraint struct {
	LocalName           string
	ImportedName        string
	ImportPath          string
	DeclaredPackageName string
	TargetFileID        string
	TargetUnitID        string
	BindingKind         string
	ResolutionSource    string
	Origin              string
	ModuleClass         basetypes.ModuleClass
	ResolutionState     basetypes.ResolutionState
}

// Request is the runtime-only input to candidate providers and adjudicators.
type Request struct {
	Edge     *basetypes.Edge
	Caller   *basetypes.Node
	Target   basetypes.ToNode
	Import   *ImportConstraint
	Receiver ReceiverConstraint
	Scope    Scope
	Call     CallShape
}

// Candidate carries one canonical target and the evidence that admitted it.
type Candidate struct {
	Node     *basetypes.Node
	Supports []basetypes.CandidateSupport
	Rank     int
}

// Support builds one runtime candidate support using the shared persisted contract.
func Support(matchType, reason, origin string, evidence basetypes.ResolutionEvidence, importPath, importedName string) basetypes.CandidateSupport {
	return basetypes.CandidateSupport{Origin: origin, MatchType: matchType, ResolutionEvidence: evidence, Reason: reason, ImportPath: importPath, ImportedName: importedName}
}

// DefaultCandidateLimit bounds the persisted candidate set used by resolver evidence.
const DefaultCandidateLimit = basetypes.DefaultPersistedCandidateLimit

// Decision is the single runtime output contract for resolved and unresolved candidate sets.
type Decision struct {
	State          basetypes.ResolutionState
	Target         *basetypes.Node
	Candidates     []Candidate
	Supports       []basetypes.CandidateSupport
	Evidence       basetypes.ResolutionEvidence
	Origin         string
	Reason         string
	Source         string
	CandidateTotal int
	CandidateLimit int
	Truncated      bool
	Conflict       bool
	AllowExpansion bool
	// Exclusions contains conflicts reevaluated for this decision, not historical diagnostics.
	Exclusions []basetypes.CandidateExclusion
}

// ApplyResult describes the persisted edge effects of one decision.
type ApplyResult struct {
	Changed           bool
	StateChanged      bool
	TargetChanged     bool
	MetadataChanged   bool
	NeedsReindex      bool
	CandidateConflict bool
}
