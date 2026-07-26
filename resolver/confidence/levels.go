// Package confidence defines unified confidence levels for each resolution evidence tier in the resolver.
package confidence

const (
	// ExactTarget represents a structured exact target within the same repository.
	ExactTarget = 0.95
	// ImportPath represents a target determined by both import path and symbol.
	ImportPath = 0.92
	// ReceiverType represents a target determined by receiver type.
	ReceiverType = 0.90
	// ReachableImport represents a target in an import-reachable directory.
	ReachableImport = 0.85
	// StrongEvidence represents a strong-match target formed by contract or composition evidence.
	StrongEvidence = 0.80
	// RepositoryFallback represents a target determined solely by same-repository constraint.
	RepositoryFallback = 0.70
	// WorkspaceMatch represents a target determined solely by same-workspace constraint.
	WorkspaceMatch = 0.60
	// Speculative represents a speculative target with type or syntax hints.
	Speculative = 0.55
	// GlobalFallback represents a global name fallback target.
	GlobalFallback = 0.50
	// DynamicFallback represents an unresolved dynamic or local-miss placeholder.
	DynamicFallback = 0.40
)
