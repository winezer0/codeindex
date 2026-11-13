package flowhttp

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	nativeanchor "github.com/winezer0/codeindex/ruleengine/codeanchor"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

// TestResolveFlowAnchorsReturnsSelectableCandidates verifies code search stays separate from path search.
func TestResolveFlowAnchorsReturnsSelectableCandidates(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := webQueryServerWithRoot(t, &httpfixture.RouteProvider{}, root)
	mux := http.NewServeMux()
	server.registerTestRoutes(mux)

	response := httpfixture.Serve(mux, http.MethodPost, "/api/codegraph/flow/anchors/resolve", `{"source_patterns":["main"]}`)
	if response.Code != http.StatusOK {
		t.Fatalf("anchor response = %d %s", response.Code, response.Body.String())
	}
	var result AnchorResolveResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	var occurrence flowAnchorOccurrence
	for _, candidate := range result.Occurrences {
		if candidate.Location.StartLine == 3 {
			occurrence = candidate
			break
		}
	}
	if occurrence.Code != "func main() {}" || occurrence.Role != "source" {
		t.Fatalf("occurrence = %+v", occurrence)
	}
	var recommended *flowAnchorCandidate
	for index := range occurrence.Candidates {
		if occurrence.Candidates[index].Recommended {
			recommended = &occurrence.Candidates[index]
			break
		}
	}
	if recommended == nil || recommended.Node == nil || recommended.Node.ID != "n1" || !recommended.Queryable {
		t.Fatalf("recommended candidate = %+v", recommended)
	}
}

// TestPresentAnchorCandidatesOmitsStructuralContainers verifies evidence-only
// matches never become selectable flow endpoints.
func TestPresentAnchorCandidatesOmitsStructuralContainers(t *testing.T) {
	presented := presentAnchorCandidates([]nativeanchor.Candidate{{
		MatchedNode: &toolscontract.NodeInfo{ID: "file", Kind: basetypes.KindFile},
		Relation:    nativeanchor.RelationContainer,
	}})
	if len(presented) != 0 {
		t.Fatalf("presented = %+v", presented)
	}
}

// TestFilterAnchorCandidatesSelectsSourcePackages verifies exact multi-package filtering.
func TestFilterAnchorCandidatesSelectsSourcePackages(t *testing.T) {
	anchors := []nativeanchor.Candidate{
		{MatchedNode: &toolscontract.NodeInfo{ID: "safe", Package: "safe", Kind: basetypes.KindFunction}},
		{MatchedNode: &toolscontract.NodeInfo{ID: "unsafe", Package: "unsafe", Kind: basetypes.KindFunction}},
		{MatchedNode: &toolscontract.NodeInfo{ID: "other", Package: "other", Kind: basetypes.KindFunction}},
	}
	for _, test := range []struct {
		name, packages string
		want           []string
	}{
		{name: "multiple packages", packages: "safe,other", want: []string{"safe", "other"}},
		{name: "no substring match", packages: "safe", want: []string{"safe"}},
		{name: "no package filter", want: []string{"safe", "unsafe", "other"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := filterAnchorCandidates(anchors, test.packages, nil)
			if len(got) != len(test.want) {
				t.Fatalf("candidates = %+v, want %v", got, test.want)
			}
			for index, candidate := range got {
				if candidate.MatchedNode.ID != test.want[index] {
					t.Fatalf("candidate %d = %s, want %s", index, candidate.MatchedNode.ID, test.want[index])
				}
			}
		})
	}
}

func TestPresentAnchorCandidatesSortsRecommendedRelationKindAndLocation(t *testing.T) {
	presented := presentAnchorCandidates([]nativeanchor.Candidate{
		{MatchedNode: &toolscontract.NodeInfo{ID: "enclosing", Kind: basetypes.KindFunction, QualName: "z.Enclosing", FilePath: "z.go", StartLine: 30}, Relation: nativeanchor.RelationEnclosing},
		{MatchedNode: &toolscontract.NodeInfo{ID: "second", Kind: basetypes.KindMethod, QualName: "b.Second", FilePath: "b.go", StartLine: 20}, Relation: nativeanchor.RelationExact},
		{MatchedNode: &toolscontract.NodeInfo{ID: "first", Kind: basetypes.KindFunction, QualName: "a.First", FilePath: "a.go", StartLine: 10}, Relation: nativeanchor.RelationExact},
		{MatchedNode: &toolscontract.NodeInfo{ID: "contained", Kind: basetypes.KindLocal, QualName: "a.value", FilePath: "a.go", StartLine: 11}, Relation: nativeanchor.RelationContained},
	})
	want := []string{"first", "second", "contained", "enclosing"}
	if len(presented) != len(want) {
		t.Fatalf("presented = %+v", presented)
	}
	for index, id := range want {
		if presented[index].Node.ID != id {
			t.Fatalf("presented[%d] = %q, want %q", index, presented[index].Node.ID, id)
		}
	}
}
