package toolscontract

import (
	"context"
	"github.com/winezer0/parser/basetypes"
)

// SourceOperationsService exposes parser-owned operation facts from the shared query session.
type SourceOperationsService interface {
	SourceOperations(context.Context, SourceOperationsRequest) (SourceOperationsResult, error)
}

const (
	SourceOperationsQueryName      = "source_operations"
	GapSyntaxSourceBudgetExhausted = "syntax_source_budget_exhausted"
	GapSyntaxLanguageUnavailable   = "syntax_language_unavailable"
	GapSyntaxOperationsUnavailable = "syntax_operations_unavailable"
	GapSyntaxOperationBudget       = "syntax_operation_budget_exhausted"
	GapSyntaxInvalidRange          = "syntax_invalid_source_range"
)

// SourceOperationsRequest bounds syntax anchors to a repository file and inventory.
type SourceOperationsRequest struct {
	FilePath     string   `json:"file_path"`
	AllowedPaths []string `json:"allowed_paths,omitempty"`
	StartLine    int      `json:"start_line,omitempty"`
	EndLine      int      `json:"end_line,omitempty"`
}

// SourceOperation is a parser-validated syntax range, not proof of propagation.
type SourceOperation struct {
	Kind               string                                      `json:"kind"`
	Text               string                                      `json:"text"`
	StartLine          int                                         `json:"start_line"`
	EndLine            int                                         `json:"end_line"`
	StartCol           int                                         `json:"start_column"` // One-based UTF-8 byte column.
	EndCol             int                                         `json:"end_column"`   // One-based UTF-8 byte column.
	StartByte          uint32                                      `json:"start_byte"`
	EndByte            uint32                                      `json:"end_byte"`
	Expressions        []basetypes.SyntaxFact                      `json:"expressions,omitempty"`
	Owner              basetypes.SyntaxFact                        `json:"owner"`
	Calls              []basetypes.SourceCallSyntaxFact            `json:"calls,omitempty"`
	Results            []basetypes.SourceResultSyntaxFact          `json:"results,omitempty"`
	Returns            []basetypes.SyntaxFact                      `json:"returns,omitempty"`
	TransparentReturns []basetypes.SourceReturnSyntaxFact          `json:"transparent_returns,omitempty"`
	NamedReturns       []basetypes.SourceNamedReturnSyntaxFact     `json:"named_returns,omitempty"`
	ForwardedReturns   []basetypes.SourceForwardedReturnSyntaxFact `json:"forwarded_returns,omitempty"`
	ProjectedReturns   []basetypes.SourceProjectedReturnSyntaxFact `json:"projected_returns,omitempty"`
	Accesses           []basetypes.SourceAccessSyntaxFact          `json:"accesses,omitempty"`
	ReceiverUses       []basetypes.SyntaxFact                      `json:"receiver_uses,omitempty"`
	BindingGaps        []string                                    `json:"binding_gaps,omitempty"`
	BindingGapFacts    []basetypes.SourceBindingGapSyntaxFact      `json:"binding_gap_facts,omitempty"`
	BindingsAvailable  bool                                        `json:"bindings_available"`
}

// SourceOperationsResult distinguishes unavailable syntax from an empty result.
type SourceOperationsResult struct {
	Operations []SourceOperation `json:"operations,omitempty"`
	Gaps       []string          `json:"gaps,omitempty"`
}

// SourceOperationFromFact preserves the parser's exact syntax identity at the query boundary.
func SourceOperationFromFact(fact basetypes.SourceOperationFact) SourceOperation {
	fact = basetypes.CloneSourceOperationFact(fact)
	return SourceOperation{Kind: fact.Type, Text: fact.Text, StartLine: fact.StartLine, EndLine: fact.EndLine, StartCol: fact.StartCol, EndCol: fact.EndCol, StartByte: fact.StartByte, EndByte: fact.EndByte, Expressions: fact.Expressions, Owner: fact.Owner, Calls: fact.Calls, Results: fact.Results, Returns: fact.Returns, TransparentReturns: fact.TransparentReturns, NamedReturns: fact.NamedReturns, ForwardedReturns: fact.ForwardedReturns, ProjectedReturns: fact.ProjectedReturns, Accesses: fact.Accesses, ReceiverUses: fact.ReceiverUses, BindingGaps: fact.BindingGaps, BindingGapFacts: fact.BindingGapFacts, BindingsAvailable: fact.BindingsAvailable}
}

// CloneSourceOperation isolates mutable syntax slices across caches and evidence snapshots.
func CloneSourceOperation(operation SourceOperation) SourceOperation {
	return SourceOperationFromFact(operation.SourceFact())
}

// SourceFact projects query transport data back to parser-owned immutable syntax facts.
func (operation SourceOperation) SourceFact() basetypes.SourceOperationFact {
	return basetypes.CloneSourceOperationFact(basetypes.SourceOperationFact{SyntaxFact: basetypes.SyntaxFact{Type: operation.Kind, Text: operation.Text, StartLine: operation.StartLine, EndLine: operation.EndLine, StartCol: operation.StartCol, EndCol: operation.EndCol, StartByte: operation.StartByte, EndByte: operation.EndByte}, Expressions: operation.Expressions, Owner: operation.Owner, Calls: operation.Calls, Results: operation.Results, Returns: operation.Returns, TransparentReturns: operation.TransparentReturns, NamedReturns: operation.NamedReturns, ForwardedReturns: operation.ForwardedReturns, ProjectedReturns: operation.ProjectedReturns, Accesses: operation.Accesses, ReceiverUses: operation.ReceiverUses, BindingGaps: operation.BindingGaps, BindingGapFacts: operation.BindingGapFacts, BindingsAvailable: operation.BindingsAvailable})
}
