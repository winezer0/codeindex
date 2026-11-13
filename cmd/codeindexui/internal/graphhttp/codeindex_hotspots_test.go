package graphhttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
)

// TestHotspotResponsePreservesNativeEvidence replaces the removed legacy node/factor conversion checks.
func TestHotspotResponsePreservesNativeEvidence(t *testing.T) {
	for _, class := range []basetypes.ModuleClass{basetypes.ModuleUnknown, basetypes.ModuleLocalProject, basetypes.ModuleWorkspace,
		basetypes.ModuleStandardLibrary, basetypes.ModuleSystem, basetypes.ModuleDependency, basetypes.ModuleGenerated} {
		t.Run(string(class), func(t *testing.T) {
			native := toolscontract.RiskHotspotsResult{ScoreVersion: "version", Total: 3, TotalExact: true, Page: 1, PageSize: 1, TotalPages: 3,
				HasMore: true, ScannedEdges: 17, ReachabilityBudget: 23, Truncated: true, TruncationReason: toolscontract.TruncationReasonLimit,
				Filter: toolscontract.RiskHotspotsRequest{IncludeExternal: true, Limit: 1},
				Hotspots: []toolscontract.RiskHotspot{{Node: toolscontract.NodeInfo{ID: "symbol", ModuleClass: class, StartCol: 3, EndCol: 9},
					Score: 17, External: true, FanIn: 2, FanOut: 3, ProjectFanOut: 1, ExternalFanOut: 1, UnknownFanOut: 1,
					EntrypointReachable: true, Factors: []string{"factor"}, FactorDetails: []toolscontract.HotspotFactorDetail{{Name: "factor", Value: 2, Weight: 3, Transform: "transform", Contribution: 6}}}},
			}
			response := projectHotspots(native)
			if !response.Available || response.Reason != "" || !reflect.DeepEqual(response.RiskHotspotsResult, native) || !reflect.DeepEqual(response.Hotspots, native.Hotspots) ||
				!reflect.DeepEqual(response.Truncation, toolscontract.QueryTruncation{Truncated: true, Reasons: []string{toolscontract.TruncationReasonLimit}, ScannedEdges: 17}) {
				t.Fatalf("response=%+v want=%+v", response, native)
			}
			encoded, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			var decoded hotspotResponse
			if err := json.Unmarshal(encoded, &decoded); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(decoded, response) {
				t.Fatalf("wire response=%+v want=%+v", decoded, response)
			}
		})
	}
}

// TestHotspotsWithoutOwnerDoesNotUseLegacyBackend reports unavailability instead of opening another service.
func TestHotspotsWithoutOwnerDoesNotUseLegacyBackend(t *testing.T) {
	server := &handler{state: newWorkspaceState(workspace.Dependencies{})}
	server.state = testWorkspaceState(t, workspace.Connection{Index: &graphapp.PreparedIndex{}})
	response := httptest.NewRecorder()
	server.hotspots(response, httptest.NewRequest(http.MethodGet, "/api/codegraph/hotspots", nil))
	var body hotspotResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || body.Available || body.Reason != hotspotUnavailableMessage || body.Hotspots == nil || len(body.Hotspots) != 0 {
		t.Fatalf("response=%d %s", response.Code, response.Body.String())
	}
}
