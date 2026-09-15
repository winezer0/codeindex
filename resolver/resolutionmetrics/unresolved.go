package resolutionmetrics

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

// UnresolvedReason explains an unresolved outcome without replacing ResolutionState.
type UnresolvedReason string

const (
	UnresolvedReasonNone                       UnresolvedReason = ""
	UnresolvedReasonParserFactMissing          UnresolvedReason = "parser_fact_missing"
	UnresolvedReasonReceiverTypeMissing        UnresolvedReason = "receiver_type_missing"
	UnresolvedReasonCallableSignatureMissing   UnresolvedReason = "callable_signature_missing"
	UnresolvedReasonExternalDeclarationMissing UnresolvedReason = "external_declaration_missing"
	UnresolvedReasonAmbiguousValidTargets      UnresolvedReason = "ambiguous_valid_targets"
	UnresolvedReasonUnsupportedDynamic         UnresolvedReason = "unsupported_dynamic"
	UnresolvedReasonUnresolvedTarget           UnresolvedReason = "unresolved_target"
)

// UnresolvedDiagnostic describes why an edge remained unresolved and whether semantic analysis can help.
type UnresolvedDiagnostic struct {
	Reason                UnresolvedReason
	NeedsSemanticProvider bool
}

// UnresolvedSummary aggregates final endpoint diagnostics without changing graph state.
type UnresolvedSummary struct {
	Total         int                      `json:"total"`
	NeedsProvider int                      `json:"needs_provider"`
	ByReason      map[UnresolvedReason]int `json:"by_reason"`
	ProviderFiles map[string]int           `json:"provider_files"`
}

// SummarizeUnresolvedDiagnostics aggregates unresolved reasons and provider demand by source file.
func SummarizeUnresolvedDiagnostics(edges []*basetypes.Edge) UnresolvedSummary {
	summary := UnresolvedSummary{ByReason: make(map[UnresolvedReason]int), ProviderFiles: make(map[string]int)}
	for _, edge := range edges {
		diagnostic := DiagnoseUnresolved(edge)
		if diagnostic.Reason == UnresolvedReasonNone {
			continue
		}
		summary.Total++
		summary.ByReason[diagnostic.Reason]++
		if diagnostic.NeedsSemanticProvider {
			summary.NeedsProvider++
			summary.ProviderFiles[edge.SourceFile]++
		}
	}
	return summary
}

// DiagnoseUnresolved classifies an existing resolver outcome without making a second resolution decision.
func DiagnoseUnresolved(edge *basetypes.Edge) UnresolvedDiagnostic {
	if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
		return UnresolvedDiagnostic{}
	}
	if edge.ResolutionState == basetypes.ResolutionAmbiguous {
		return UnresolvedDiagnostic{Reason: UnresolvedReasonAmbiguousValidTargets}
	}
	if dynamicdispatch.IsEdge(edge) {
		return UnresolvedDiagnostic{Reason: UnresolvedReasonUnsupportedDynamic}
	}
	if edge.Kind == basetypes.EdgeArgOf || edge.Kind == basetypes.EdgeReturnsTo {
		return UnresolvedDiagnostic{Reason: UnresolvedReasonCallableSignatureMissing, NeedsSemanticProvider: true}
	}
	target := basetypes.ToNodeFromID(edge.To)
	if memberTarget(target) {
		if target.TypeName == "" && edgeReceiverType(edge) == "" {
			return UnresolvedDiagnostic{Reason: UnresolvedReasonReceiverTypeMissing, NeedsSemanticProvider: true}
		}
		return UnresolvedDiagnostic{Reason: UnresolvedReasonExternalDeclarationMissing, NeedsSemanticProvider: basetypes.IsExternalEdge(edge)}
	}
	if parserFactReason(edge) {
		return UnresolvedDiagnostic{Reason: UnresolvedReasonParserFactMissing}
	}
	if basetypes.IsExternalEdge(edge) {
		return UnresolvedDiagnostic{Reason: UnresolvedReasonExternalDeclarationMissing, NeedsSemanticProvider: true}
	}
	return UnresolvedDiagnostic{Reason: UnresolvedReasonUnresolvedTarget}
}

func memberTarget(target basetypes.ToNode) bool {
	return target.NodeKind == basetypes.KindMethod || target.NodeKind == basetypes.KindField || target.Method != ""
}

func edgeReceiverType(edge *basetypes.Edge) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	return strings.TrimSpace(value)
}

func parserFactReason(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	target := basetypes.ToNodeFromID(edge.To)
	if target.NodeKind == basetypes.KindLocal || target.NodeKind == basetypes.KindVariable || target.NodeKind == basetypes.KindParam {
		return true
	}
	reason, _ := edge.Meta[basetypes.MetaResolverReason].(string)
	return reason == basetypes.ResolverReasonLocalMiss
}
