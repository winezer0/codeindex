package toolscontract

const (
	SourceOperationsQueryName      = "source_operations"
	GapSyntaxSourceBudgetExhausted = "syntax_source_budget_exhausted"
	GapSyntaxLanguageUnavailable   = "syntax_language_unavailable"
	GapSyntaxOperationsUnavailable = "syntax_operations_unavailable"
	GapSyntaxOperationBudget       = "syntax_operation_budget_exhausted"
)

// SourceOperationsRequest bounds syntax anchors to a repository file and inventory.
type SourceOperationsRequest struct {
	FilePath     string   `json:"file_path"`
	AllowedPaths []string `json:"allowed_paths,omitempty"`
}

// SourceOperation is a parser-validated syntax range, not proof of propagation.
type SourceOperation struct {
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

// SourceOperationsResult distinguishes unavailable syntax from an empty result.
type SourceOperationsResult struct {
	Operations []SourceOperation `json:"operations,omitempty"`
	Gaps       []string          `json:"gaps,omitempty"`
}
