package graphhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

// TestHTTPGraphAllPreservesPersistedUNRS verifies the real SQLite-to-Web path.
// The unresolved target is deliberately absent from nodes: it must appear only
// as a view projection and must not inflate the persisted node count.
func TestHTTPGraphAllPreservesPersistedUNRS(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "codeindex.sqlite")
	writer, err := graph_sqlite.Open(filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}); err != nil {
		t.Fatal(err)
	}

	source := &basetypes.Node{
		Kind: basetypes.KindFile, Name: "embeds.go", QualName: "internal/embeds/embeds.go",
		FilePath: "internal/embeds/embeds.go", StartLine: 12, Language: basetypes.LanguageGo,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
	}
	source.InitNodeID()
	if err := writer.AddNodeContext(ctx, source); err != nil {
		t.Fatal(err)
	}
	candidateIDs := []string{
		addUNRSCandidate(t, writer, "repo-a", "gopkg.in/yaml.v3"),
		addUNRSCandidate(t, writer, "repo-b", "gopkg.in/yaml.v3"),
	}
	unresolvedID := (basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "yaml.v3", PkgName: "gopkg.in/yaml.v3",
		Language: basetypes.LanguageGo, Version: "v3.0.1",
	}).ToNodeID()
	if err := writer.AddEdgeContext(ctx, &basetypes.Edge{
		From: source.ID, To: unresolvedID, Kind: basetypes.EdgeDependsOnModule,
		SourceFile: source.FilePath, Line: source.StartLine, Origin: basetypes.OriginASTInferredFallback,
		Meta: map[string]any{
			basetypes.MetaResolverReason: basetypes.ResolverReasonAmbiguousFallback,
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
				{CandidateID: candidateIDs[0], Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchModuleIdentity, Reason: "same_scope_identity_ambiguous"}}},
				{CandidateID: candidateIDs[1], Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchModuleIdentity, Reason: "same_scope_identity_ambiguous"}}},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	count, err := writer.NodeCountContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("persisted node count = %d, want source plus two candidates", count)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	provider, err := graph_sqlite.OpenReadOnlyValidated(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := provider.Close(); err != nil {
			t.Error(err)
		}
	})
	server := webQueryServer(t, provider)
	handler := http.NewServeMux()
	server.registerTestRoutes(handler)
	response := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/graph/all?limit=2", "")
	if response.Code != http.StatusOK {
		t.Fatalf("graph response = %d %s", response.Code, response.Body.String())
	}
	var body struct {
		Nodes []struct {
			ID       string `json:"id"`
			Kind     string `json:"kind"`
			ViewOnly bool   `json:"view_only"`
		} `json:"nodes"`
		Edges []struct {
			From              string                        `json:"from"`
			To                string                        `json:"to"`
			Kind              string                        `json:"kind"`
			State             string                        `json:"state"`
			ResolverReason    string                        `json:"resolver_reason"`
			CandidateNodeIDs  []string                      `json:"candidate_node_ids"`
			CandidateEvidence []basetypes.CandidateEvidence `json:"candidate_evidence"`
		} `json:"edges"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Nodes) != 2 || len(body.Edges) != 1 {
		t.Fatalf("graph projection = %d nodes, %d edges, want source/boundary and one edge", len(body.Nodes), len(body.Edges))
	}
	boundary := body.Nodes[1]
	edge := body.Edges[0]
	if !boundary.ViewOnly || boundary.Kind != "unresolved_target" || boundary.ID != unresolvedID {
		t.Fatalf("boundary node = %+v, want view-only unresolved target", boundary)
	}
	if edge.From != source.ID || edge.To != unresolvedID || edge.Kind != string(basetypes.EdgeDependsOnModule) || edge.State != string(querypolicy.StateUnresolved) {
		t.Fatalf("projected edge = %+v, want potential module UNRS edge", edge)
	}
	if edge.ResolverReason != basetypes.ResolverReasonAmbiguousFallback || len(edge.CandidateNodeIDs) != 2 || len(edge.CandidateEvidence) != 2 {
		t.Fatalf("projected edge audit fields = %+v, want two candidates and evidence", edge)
	}
	persisted, err := provider.QueryNodesContext(ctx, graph_store.NodeQuery{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(persisted) != 3 {
		t.Fatalf("persisted node count after projection = %d, want 3", len(persisted))
	}
	for _, node := range persisted {
		if node.ID == unresolvedID {
			t.Fatalf("UNRS target became a persisted node: %+v", node)
		}
	}
	assertUNRSStatsMatchNodeProjection(t, handler)
}

// assertUNRSStatsMatchNodeProjection keeps the overview count aligned with the deduplicated UNRS node view.
func assertUNRSStatsMatchNodeProjection(t *testing.T, handler http.Handler) {
	t.Helper()
	statsResponse := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/stats", "")
	if statsResponse.Code != http.StatusOK {
		t.Fatalf("stats response = %d %s", statsResponse.Code, statsResponse.Body.String())
	}
	var stats scopedStatsResponse
	if err := json.Unmarshal(statsResponse.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	unrsResponse := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/unrs?mode=nodes&page=1&pageSize=100", "")
	if unrsResponse.Code != http.StatusOK {
		t.Fatalf("UNRS response = %d %s", unrsResponse.Code, unrsResponse.Body.String())
	}
	var unrsPage struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(unrsResponse.Body.Bytes(), &unrsPage); err != nil {
		t.Fatal(err)
	}
	if stats.UNRSTargetNodeCount != unrsPage.Total || unrsPage.Total != 1 {
		t.Fatalf("UNRS target count = stats %d, node projection %d; want both 1", stats.UNRSTargetNodeCount, unrsPage.Total)
	}
}

func addUNRSCandidate(t *testing.T, writer *graph_sqlite.Store, repoPrefix, pkgName string) string {
	t.Helper()
	scopeID, err := scope.BuildScopeID("ws", repoPrefix, ".")
	if err != nil {
		t.Fatal(err)
	}
	node := &basetypes.Node{
		Kind: basetypes.KindModule, Name: "yaml.v3", QualName: pkgName, PkgName: pkgName,
		Language: basetypes.LanguageGo, Version: "v3.0.1", ModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal,
		WorkspaceID: "ws", RepoPrefix: repoPrefix, ProjectID: ".", ScopeID: scopeID,
	}
	node.InitNodeID()
	if err := writer.AddNodeContext(context.Background(), node); err != nil {
		t.Fatal(err)
	}
	return node.ID
}
