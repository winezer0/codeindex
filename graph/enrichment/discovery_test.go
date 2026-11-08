package enrichment

import (
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestNativeEnhancementDiscovery preserves partial discovery facts and native revision ownership.
func TestNativeEnhancementDiscovery(t *testing.T) {
	native := toolscontract.ValueFlowDiscoveryResult{AnalysisRevision: analysiscontract.Current(3), Candidates: []toolscontract.ValueFlowDiscoveryCandidate{{Node: toolscontract.NodeInfo{ID: "owner", FilePath: "a.go", Language: "go"}, Score: 1, Ambiguous: true, Evidence: []string{"native"}}}}
	candidates, err := CandidatesFromDiscovery(native)
	if err != nil || len(candidates) != 1 || candidates[0].Revision != native.AnalysisRevision.CacheKey() || !candidates[0].Ambiguous {
		t.Fatalf("candidates=%+v error=%v", candidates, err)
	}
	candidates[0].Evidence[0] = "changed"
	if native.Candidates[0].Evidence[0] != "native" {
		t.Fatal("candidate evidence aliases discovery")
	}
	native.Truncation = toolscontract.QueryTruncation{Truncated: true, Reasons: []string{"limit"}, ScannedNodes: 2, ScannedEdges: 3, Depth: 4}
	candidates, err = CandidatesFromDiscovery(native)
	var incomplete *CandidateDiscoveryError
	if len(candidates) != 1 || !errors.As(err, &incomplete) || incomplete.Error() != discoveryIncompleteMessage || !reflect.DeepEqual(incomplete.Truncation, native.Truncation) {
		t.Fatalf("partial=%+v error=%v", candidates, err)
	}
	incomplete.Truncation.Reasons[0] = "changed"
	if native.Truncation.Reasons[0] != "limit" {
		t.Fatal("loss aliases native reasons")
	}
	ids := []string{"owner"}
	request := DiscoveryRequest(ids, FullValueFlowBudget{MaxCandidates: 1, MaxTraversalDepth: 2, MaxTraversalNodes: 3, MaxTraversalEdges: 4, MaxFunctionFanout: 5})
	ids[0] = "changed"
	if request.EndpointIDs[0] != "owner" || request.Budget != (toolscontract.ValueFlowDiscoveryBudget{MaxCandidates: 1, MaxDepth: 2, MaxNodes: 3, MaxEdges: 4, MaxFanout: 5}) {
		t.Fatalf("request=%+v", request)
	}
}
