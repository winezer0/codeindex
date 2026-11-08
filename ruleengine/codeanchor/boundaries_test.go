package codeanchor

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestBindingRoles retains code-only, execution-only, callable and value evidence independently.
func TestBindingRoles(t *testing.T) {
	for _, test := range []struct {
		name      string
		candidate Candidate
		want      Binding
	}{
		{"empty", Candidate{}, Binding{EvidenceStatus: StatusCodeOnly, GapCodes: []string{StatusCodeOnly}}},
		{"evidence_without_owner", Candidate{MatchedNode: &toolscontract.NodeInfo{ID: "field", Kind: basetypes.KindField}}, Binding{MatchedNodeID: "field", EvidenceStatus: toolscontract.FlowPathExecutionOnly, GapCodes: []string{GapTraversalNodeMissing}}},
		{"callable", Candidate{MatchedNode: &toolscontract.NodeInfo{ID: "fn", Kind: basetypes.KindFunction}}, Binding{MatchedNodeID: "fn", TraversalNodeID: "fn", EvidenceStatus: basetypes.ValueProofCandidate}},
		{"invalid_owner", Candidate{CallableNode: &toolscontract.NodeInfo{ID: "value", Kind: basetypes.KindLocal}}, Binding{EvidenceStatus: StatusCodeOnly, GapCodes: []string{StatusCodeOnly}}},
		{"fallback", Candidate{CallableNode: &toolscontract.NodeInfo{ID: "fn", Kind: basetypes.KindFunction}, LocationSource: StatusCallableFallback}, Binding{TraversalNodeID: "fn", LocationSource: StatusCallableFallback, EvidenceStatus: basetypes.ValueProofCandidate}},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, role := range []rule.EndpointRole{rule.EndpointSource, rule.EndpointSink} {
				want := test.want
				want.Role = role
				if got := Bind(test.candidate, role); !reflect.DeepEqual(got, want) {
					t.Fatalf("binding=%#v; want=%#v", got, want)
				}
			}
		})
	}
	result := Resolution{Candidates: []Candidate{{}, {MatchedNode: &toolscontract.NodeInfo{}}, {MatchedNode: &toolscontract.NodeInfo{ID: "a"}}, {CallableNode: &toolscontract.NodeInfo{ID: "a"}}, {CallableNode: &toolscontract.NodeInfo{ID: "b"}}}}
	if got, want := result.CandidateIDs(), []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids=%v; want=%v", got, want)
	}
}

// TestCallableErrorsAndScope prevents a fallback from changing the selected rule scope.
func TestCallableErrorsAndScope(t *testing.T) {
	request := ResolveRequest{Range: SourceRange{FilePath: "main.go", StartLine: 2}, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "s"}
	backend := errors.New("callable failed")
	for _, test := range []struct {
		name       string
		node       toolscontract.NodeInfo
		failure    error
		exact      bool
		wantStatus string
	}{
		{"foreign_workspace", toolscontract.NodeInfo{ID: "fn", WorkspaceID: "other", RepoPrefix: "r", ProjectID: "p", ScopeID: "s"}, nil, false, StatusCodeOnly},
		{"foreign_repo", toolscontract.NodeInfo{ID: "fn", WorkspaceID: "w", RepoPrefix: "other", ProjectID: "p", ScopeID: "s"}, nil, false, StatusCodeOnly},
		{"foreign_project", toolscontract.NodeInfo{ID: "fn", WorkspaceID: "w", RepoPrefix: "r", ProjectID: "other", ScopeID: "s"}, nil, false, StatusCodeOnly},
		{"foreign_scope", toolscontract.NodeInfo{ID: "fn", WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "other"}, nil, false, StatusCodeOnly},
		{"empty_callable", toolscontract.NodeInfo{}, nil, false, StatusCodeOnly},
		{"fallback_backend", toolscontract.NodeInfo{}, backend, false, ""},
		{"ownership_backend", toolscontract.NodeInfo{}, backend, true, StatusMatched},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := &catalogSource{call: func(_ context.Context, got toolscontract.EnclosingCallableRangeRequest) (toolscontract.EnclosingCallableResult, error) {
				want := toolscontract.EnclosingCallableRangeRequest{FilePath: "main.go", StartLine: 2, EndLine: 2, WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "s"}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("request=%#v; want=%#v", got, want)
				}
				return toolscontract.EnclosingCallableResult{Callable: test.node}, test.failure
			}}
			if test.exact {
				source.query = scopedCatalogQuery(func(context.Context, toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
					node := anchorFact("value")
					node.Kind = basetypes.KindLocal
					return toolscontract.NodeCatalogResult{Nodes: []toolscontract.NodeInfo{node}}, nil
				}, request)
			}
			result, err := Resolve(t.Context(), source, request)
			if !errors.Is(err, test.failure) || result.Status != test.wantStatus {
				t.Fatalf("result=%#v; error=%v", result, err)
			}
		})
	}
}

// TestRankingGeometry covers unknown positions, duplicate evidence and all structural range relations.
func TestRankingGeometry(t *testing.T) {
	target := SourceRange{FilePath: "main.go", StartLine: 5, EndLine: 7, StartCol: 3, EndCol: 9}
	for _, test := range []struct {
		name     string
		node     toolscontract.NodeInfo
		relation RangeRelation
		eligible bool
	}{
		{"exact", toolscontract.NodeInfo{StartLine: 5, EndLine: 7}, RelationExact, true},
		{"enclosing", toolscontract.NodeInfo{StartLine: 4, EndLine: 8}, RelationEnclosing, true},
		{"contained", toolscontract.NodeInfo{StartLine: 6, EndLine: 6}, RelationContained, true},
		{"container", toolscontract.NodeInfo{Kind: basetypes.KindFile, StartLine: 1, EndLine: 9}, RelationContainer, true},
		{"unknown_line", toolscontract.NodeInfo{}, RelationContained, false},
		{"before", toolscontract.NodeInfo{StartLine: 1, EndLine: 3}, RelationContained, false},
		{"after", toolscontract.NodeInfo{StartLine: 9, EndLine: 10}, RelationContained, false},
		{"missing_end", toolscontract.NodeInfo{StartLine: 6}, RelationContained, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.node.ID, test.node.FilePath = test.name, "main.go"
			result := rankCandidates([]*toolscontract.NodeInfo{nil, {}, &test.node, &test.node}, target, "")
			if (len(result) > 0) != test.eligible {
				t.Fatalf("result=%#v", result)
			}
			if test.eligible && (len(result) != 1 || result[0].Relation != test.relation) {
				t.Fatalf("result=%#v", result)
			}
		})
	}
	oneLine := SourceRange{FilePath: "main.go", StartLine: 5, EndLine: 5, StartCol: 3, EndCol: 9}
	for _, test := range []struct {
		name              string
		start, end        int
		overlap, contains bool
	}{
		{"left", 1, 2, false, false}, {"right", 10, 11, false, false}, {"narrow", 4, 8, true, false}, {"enclosing", 1, 12, true, true}, {"unknown", 0, 0, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := &toolscontract.NodeInfo{StartLine: 5, EndLine: 5, StartCol: test.start, EndCol: test.end}
			_, ok := overlapMetrics(node, oneLine)
			if ok != test.overlap || containsRange(node, oneLine) != test.contains {
				t.Fatalf("overlap=%v contains=%v", ok, containsRange(node, oneLine))
			}
		})
	}
	if got := normalizeRange(SourceRange{FilePath: "main.go", StartLine: -1, EndLine: -1, StartCol: -1, EndCol: -1}); got != (SourceRange{FilePath: "main.go", StartLine: 1, EndLine: 1}) {
		t.Fatalf("range=%#v", got)
	}
	root := t.TempDir()
	if !sameFile("main.go", filepath.Join(root, "main.go"), root) || sameFile("main.go", "other.go", root) || len(pathVariants("", "")) != 0 {
		t.Fatal("path identity mismatch")
	}
	for _, kind := range []basetypes.NodeKind{basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure, basetypes.KindParam, basetypes.KindField, basetypes.KindLocal, basetypes.KindConstant, basetypes.KindVariable, basetypes.KindFile} {
		if nodeKindRank(kind) <= 0 {
			t.Fatalf("rank=%s", kind)
		}
	}
	if got := filterScope([]*toolscontract.NodeInfo{nil, {ID: "a", ScopeID: "s"}, {ID: "b", ScopeID: "other"}}, ResolveRequest{ScopeID: "s"}); len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("scope=%#v", got)
	}
}
