package resolver

import resolverconfidence "github.com/winezer0/codeindex/resolver/confidence"

const (
	// ConfidenceExactTarget represents a structured exact target within the same repository.
	ConfidenceExactTarget = resolverconfidence.ExactTarget
	// ConfidenceImportPath represents a target determined by both import path and symbol.
	ConfidenceImportPath = resolverconfidence.ImportPath
	// ConfidenceReceiverType represents a target determined by receiver type.
	ConfidenceReceiverType = resolverconfidence.ReceiverType
	// ConfidenceReachableImport represents a target in an import-reachable directory.
	ConfidenceReachableImport = resolverconfidence.ReachableImport
	// ConfidenceRepositoryFallback represents a target determined solely by same-repository constraint.
	ConfidenceRepositoryFallback = resolverconfidence.RepositoryFallback
	// ConfidenceWorkspaceMatch represents a target determined solely by same-workspace constraint.
	ConfidenceWorkspaceMatch = resolverconfidence.WorkspaceMatch
	// ConfidenceDynamicFallback represents an unresolved dynamic placeholder.
	ConfidenceDynamicFallback = resolverconfidence.DynamicFallback
	// ConfidenceSpeculative represents a speculative target with type or syntax hints.
	ConfidenceSpeculative = resolverconfidence.Speculative
	// ConfidenceGlobalFallback represents a global name fallback target.
	ConfidenceGlobalFallback = resolverconfidence.GlobalFallback
)
