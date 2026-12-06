package indexer_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

const httpObservationFormat = "HTTP_FLOW_OBSERVATION=%s"

type httpPairObservation struct {
	Test               string                      `json:"test"`
	Language           string                      `json:"language"`
	Source             string                      `json:"source"`
	Target             string                      `json:"target"`
	SourceFile         string                      `json:"source_file"`
	SourceLine         int                         `json:"source_line"`
	SourceColumn       int                         `json:"source_column"`
	TargetFile         string                      `json:"target_file"`
	TargetLine         int                         `json:"target_line"`
	TargetColumn       int                         `json:"target_column"`
	Direction          querypolicy.Direction       `json:"direction"`
	ExpectedReachable  bool                        `json:"expected_reachable"`
	ExpectedProof      string                      `json:"expected_proof"`
	RequireAllProofs   bool                        `json:"require_all_proofs"`
	VerifiedPaths      int                         `json:"verified_paths"`
	CandidatePaths     int                         `json:"candidate_paths"`
	OtherPaths         int                         `json:"other_paths"`
	GapCodes           map[string]int              `json:"gap_codes"`
	LocatedDiagnostics int                         `json:"located_diagnostics"`
	Diagnostics        []httpDiagnosticObservation `json:"diagnostics,omitempty"`
	Truncated          bool                        `json:"truncated"`
}

type httpDiagnosticObservation struct {
	Code   string `json:"code"`
	File   string `json:"file"`
	Symbol string `json:"symbol"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type httpPairEndpoints struct {
	source, target *basetypes.Node
	direction      querypolicy.Direction
}

type httpModelOperation struct {
	Model      string `json:"model"`
	EdgeKind   string `json:"edge_kind"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	Column     int    `json:"column"`
	Caller     string `json:"caller"`
	CallSite   string `json:"call_site"`
	Occurrence string `json:"occurrence"`
	Field      string `json:"field"`
}

type httpCallObservation struct {
	File       string `json:"file"`
	Line       int    `json:"line"`
	Column     int    `json:"column"`
	Caller     string `json:"caller"`
	CallSite   string `json:"call_site"`
	Occurrence string `json:"occurrence"`
	Resolved   bool   `json:"resolved"`
}

// logHTTPPairObservation records actual query outcomes separately from their frozen expectations.
func logHTTPPairObservation(t *testing.T, endpoints httpPairEndpoints, expected httpPairExpectation, result graphquery.QueryResult) {
	if !testObservationsEnabled() {
		return
	}
	observation := httpPairObservation{Test: t.Name(), Language: endpoints.source.Language, Source: endpoints.source.Name, Target: endpoints.target.Name,
		SourceFile: endpoints.source.FilePath, SourceLine: endpoints.source.StartLine, SourceColumn: endpoints.source.StartCol,
		TargetFile: endpoints.target.FilePath, TargetLine: endpoints.target.StartLine, TargetColumn: endpoints.target.StartCol,
		Direction: endpoints.direction, ExpectedReachable: expected.reachable, ExpectedProof: expected.proof, RequireAllProofs: !expected.anyVerified, Truncated: result.Truncated, GapCodes: map[string]int{}}
	for _, path := range result.Paths {
		switch path.ValueProof {
		case basetypes.ValueProofVerified:
			observation.VerifiedPaths++
		case basetypes.ValueProofCandidate:
			observation.CandidatePaths++
		default:
			observation.OtherPaths++
		}
	}
	for _, gap := range result.Gaps {
		observation.GapCodes[gap.Code]++
		if gap.Diagnostic != nil && gap.Diagnostic.Line > 0 && gap.Diagnostic.Column > 0 {
			observation.LocatedDiagnostics++
			observation.Diagnostics = append(observation.Diagnostics, httpDiagnosticObservation{Code: gap.Code, File: gap.Diagnostic.FilePath,
				Symbol: gap.Diagnostic.Symbol, Line: gap.Diagnostic.Line, Column: gap.Diagnostic.Column})
		}
	}
	wire, err := json.Marshal(observation)
	require.NoError(t, err)
	t.Logf(httpObservationFormat, wire)
}

// logHTTPGraphObservation reports native graph facts without treating effect edges as completed API coverage.
func logHTTPGraphObservation(t *testing.T, store graph_store.Store, language string) {
	if !testObservationsEnabled() {
		return
	}
	observation := struct {
		Test            string                `json:"test"`
		Language        string                `json:"language"`
		Calls           int                   `json:"calls"`
		UnresolvedCalls int                   `json:"unresolved_calls"`
		ModelEffects    map[string]int        `json:"model_effects"`
		ModelOperations []httpModelOperation  `json:"model_operations,omitempty"`
		CallOperations  []httpCallObservation `json:"call_operations,omitempty"`
	}{Test: t.Name(), Language: language, ModelEffects: map[string]int{}}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind == basetypes.EdgeCalls {
			observation.Calls++
			resolved := basetypes.ToNodeFromID(edge.To).IsResolved
			fact := basetypes.DataflowFactFromEdge(edge)
			observation.CallOperations = append(observation.CallOperations, httpCallObservation{File: edge.SourceFile, Line: edge.Line,
				Column: edge.SourceCol, Caller: edge.From, CallSite: fact.CallSiteID, Occurrence: fact.OccurrenceID, Resolved: resolved})
			if !resolved {
				observation.UnresolvedCalls++
			}
		}
		if model, ok := edge.Meta[basetypes.MetaContentModel].(string); ok && model != "" {
			observation.ModelEffects[model]++
			fact := basetypes.DataflowFactFromEdge(edge)
			field, _ := edge.Meta[basetypes.MetaFieldPath].(string)
			if field == "" && edge.Meta[basetypes.MetaContainerKeyState] == basetypes.ValueKeyKnown {
				field, _ = edge.Meta[basetypes.MetaContainerKey].(string)
			}
			observation.ModelOperations = append(observation.ModelOperations, httpModelOperation{Model: model, EdgeKind: string(edge.Kind), File: edge.SourceFile,
				Line: edge.Line, Column: edge.SourceCol, Caller: fact.CallerCallable, CallSite: fact.CallSiteID, Occurrence: fact.OccurrenceID, Field: field})
		}
	}
	wire, err := json.Marshal(observation)
	require.NoError(t, err)
	t.Logf(httpObservationFormat, wire)
}
