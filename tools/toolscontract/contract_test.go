package toolscontract

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestQueryContractStableValues(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "version", got: QueryContractVersion, want: "codeindex-query-v86-full-file-snapshots"},
		{name: "node catalog operation", got: QueryNodesName, want: "query_nodes"},
		{name: "limit", got: TruncationReasonLimit, want: "limit"},
		{name: "maximum depth", got: TruncationReasonMaxDepth, want: "max_depth"},
		{name: "scan budget", got: TruncationReasonScanBudget, want: "scan_budget"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.got != test.want {
				t.Fatalf("value = %q, want %q", test.got, test.want)
			}
		})
	}
}
func TestEdgeInfoJSONPreservesOriginEvidence(t *testing.T) {
	input := EdgeInfo{
		From: "caller", To: "target", Kind: basetypes.EdgeCalls,
		Origin: basetypes.OriginSpeculative, FactOrigin: "enriched_facts", AnalysisRevision: "r2", Confidence: 0.2,
		SemanticSource: "java-lsp", ResolverReason: "speculative_dispatch", Speculative: true,
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal EdgeInfo: %v", err)
	}
	for _, field := range []string{"\"origin\":\"speculative\"", "\"fact_origin\":\"enriched_facts\"", "\"analysis_revision\":\"r2\"", "\"confidence\":0.2", "\"semantic_source\":\"java-lsp\"", "\"resolver_reason\":\"speculative_dispatch\"", "\"speculative\":true"} {
		if !strings.Contains(string(raw), field) {
			t.Fatalf("JSON %s missing field %s", raw, field)
		}
	}
	var decoded EdgeInfo
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal EdgeInfo: %v", err)
	}
	if decoded.SemanticSource != input.SemanticSource || decoded.ResolverReason != input.ResolverReason || decoded.FactOrigin != input.FactOrigin || decoded.AnalysisRevision != input.AnalysisRevision || !decoded.Speculative {
		t.Fatalf("decoded EdgeInfo = %+v, want provenance fields", decoded)
	}
}

func TestGraphQueryResultJSONPreservesFlowDiagnostics(t *testing.T) {
	input := GraphQueryResult{
		QueryType:      "find_taint_paths",
		PotentialPaths: []PotentialPath{{Status: "candidate", BoundaryRef: EdgeRef{From: "a", To: "b"}}},
		Gaps:           []Gap{{Code: "source_binding_missing", From: "a", To: "b"}},
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"potential_paths"`, `"status":"candidate"`, `"gaps"`, `"code":"source_binding_missing"`} {
		if !strings.Contains(string(raw), field) {
			t.Fatalf("JSON %s missing field %s", raw, field)
		}
	}
}

func TestTypeResolutionJSONPreservesDiagnosticContract(t *testing.T) {
	input := TypeResolutionResult{
		Candidates: []TypeCandidateInfo{{SourceID: "value", Target: basetypes.ToNode{ID: "type", NodeKind: basetypes.KindType, Name: "Type", IsResolved: true}, Role: basetypes.TypeCandidateValue, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Classification: TypeClassificationInfo{State: basetypes.ResolutionStateResolvedName}}},
		Capacity:   []basetypes.TypeCandidateCapacityFact{{Provider: "lsp", Role: basetypes.TypeCandidateValue, OriginalCount: 9, RetainedCount: 8, Overflowed: true}},
		Conflicts:  []TypeConflictInfo{{CanonicalKeys: []string{"a", "b"}}},
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"source_id":"value"`, `"classification":{"state":"resolved"}`, `"original_count":9`, `"retained_count":8`, `"overflowed":true`, `"canonical_keys":["a","b"]`, `"used_fallback":false`} {
		if !strings.Contains(string(encoded), field) {
			t.Fatalf("JSON %s missing field %s", encoded, field)
		}
	}
}
func TestEdgeInfoJSONPreservesResolutionCandidates(t *testing.T) {
	input := EdgeInfo{
		From: "import", To: "unresolved-module", Kind: basetypes.EdgeDependsOnModule,
		ResolutionState: "unresolved", CandidateNodeIDs: []string{"module-a", "module-b"},
		CandidateEvidence: []basetypes.CandidateEvidence{{
			CandidateID: "module-a", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchModuleIdentity, Reason: "same_scope_identity_ambiguous"}},
		}},
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal EdgeInfo: %v", err)
	}
	for _, field := range []string{"\"resolution_state\":\"unresolved\"", "\"candidate_node_ids\"", "\"candidate_evidence\""} {
		if !strings.Contains(string(raw), field) {
			t.Fatalf("JSON %s missing field %s", raw, field)
		}
	}
	var decoded EdgeInfo
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal EdgeInfo: %v", err)
	}
	if decoded.ResolutionState != input.ResolutionState || len(decoded.CandidateNodeIDs) != 2 || len(decoded.CandidateEvidence) != 1 {
		t.Fatalf("decoded EdgeInfo = %+v, want resolution candidates", decoded)
	}
}
func TestErrorCodeStableTransportValues(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "cancelled", err: context.Canceled, want: "cancelled"},
		{name: "deadline", err: context.DeadlineExceeded, want: "deadline_exceeded"},
		{name: "capability", err: ErrCapabilityUnavailable, want: "capability_unavailable"},
		{name: "backend", err: WrapBackendError("query", errors.New("closed")), want: "backend_unavailable"},
		{name: "nil store", err: ErrNilStore, want: "nil_store"},
		{name: "empty query", err: ErrEmptyQuery, want: "empty_query"},
		{name: "node missing", err: ErrNodeNotFound, want: "node_not_found"},
		{name: "ambiguous scope", err: ErrAmbiguousScope, want: "ambiguous_scope"},
		{name: "search root", err: ErrSearchRootRequired, want: "search_root_required"},
		{name: "hotspot kind", err: ErrInvalidHotspotNodeKind, want: "invalid_hotspot_node_kind"},
		{name: "internal", err: errors.New("unexpected"), want: "internal_error"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ErrorCode(test.err); got != test.want {
				t.Fatalf("ErrorCode(%v) = %q, want %q", test.err, got, test.want)
			}
		})
	}
	if got := ErrorCode(nil); got != "" {
		t.Fatalf("ErrorCode(nil) = %q, want empty", got)
	}
	if WrapBackendError("query", nil) != nil {
		t.Fatal("WrapBackendError(nil) must remain nil")
	}
}
func TestQueryErrorsAreDistinct(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "nil store", err: ErrNilStore},
		{name: "empty query", err: ErrEmptyQuery},
		{name: "node not found", err: ErrNodeNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.err == nil {
				t.Fatal("error is nil")
			}
		})
	}
	if ErrNilStore == ErrEmptyQuery || ErrNilStore == ErrNodeNotFound || ErrEmptyQuery == ErrNodeNotFound {
		t.Fatal("query errors must be distinct")
	}
}
func TestCallPathGapJSONPreservesEvidenceAndUnknownLowerBound(t *testing.T) {
	value := Gap{
		Code: "dynamic_dispatch_boundary", BreakpointNodeID: "caller", TargetNodeID: "sink",
		DispatchReason: "ambiguous_candidates", CandidateNodeIDs: []string{"impl-a"},
		EvidenceEdges: []EdgeInfo{{From: "caller", To: "iface", Kind: basetypes.EdgeReferences}},
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	text := string(encoded)
	for _, field := range []string{"breakpoint_node_id", "target_node_id", "dispatch_reason", "candidate_node_ids", "evidence_edges"} {
		if !strings.Contains(text, `"`+field+`"`) {
			t.Fatalf("JSON = %s, missing %s", text, field)
		}
	}
	if !strings.Contains(text, `"lower_bound":null`) {
		t.Fatalf("JSON = %s, want null lower_bound", text)
	}
}
func TestPotentialSinkFindingJSONKeepsBoundaryAndPathTogether(t *testing.T) {
	value := ReachableSinksResult{
		PotentialFindings: []PotentialSinkFinding{{
			Sink: PotentialSinkInfo{
				Edge:         EdgeInfo{From: "handler", To: "unresolved-command", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7},
				ImportPath:   "os/exec",
				ImportedName: "Command",
				CallName:     "Command",
				Confidence:   0.72,
				Reason:       "import_candidate",
				Candidates: []basetypes.CandidateEvidence{{
					CandidateID: "stdlib-command", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchImportPath,
						ResolutionEvidence: basetypes.EvidenceExplicitImport, Reason: "stdlib catalog candidate", ImportPath: "os/exec", ImportedName: "Command"}},
				}},
			},
			Path: GraphPath{NodeIDs: []string{"source", "handler"}, Edges: []EdgeInfo{{From: "source", To: "handler", Kind: basetypes.EdgeCalls}}},
		}},
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	want := `{"root":{"id":"","kind":"","name":""},"potential_findings":[{"sink":{"edge":{"from":"handler","to":"unresolved-command","kind":"calls","source_file":"main.go","line":7},"import_path":"os/exec","imported_name":"Command","call_name":"Command","confidence":0.72,"reason":"import_candidate","candidates":[{"candidate_id":"stdlib-command","supports":[{"match_type":"import_path","resolution_evidence":16,"reason":"stdlib catalog candidate","import_path":"os/exec","imported_name":"Command"}]}]},"path":{"node_ids":["source","handler"],"edges":[{"from":"source","to":"handler","kind":"calls"}],"lower_bound":null}}],"scanned_nodes":0,"scanned_edges":0,"truncated":false}`
	if string(encoded) != want {
		t.Fatalf("JSON = %s, want %s", encoded, want)
	}
}
