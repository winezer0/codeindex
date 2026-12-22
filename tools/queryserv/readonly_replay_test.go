package queryserv

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestReadOnlyQueryReplay replays explicit acceptance inputs without rebuilding the frozen index.
func TestReadOnlyQueryReplay(t *testing.T) {
	root := os.Getenv("CODEINDEX_QUERY_REPLAY_ROOT")
	input := os.Getenv("CODEINDEX_QUERY_REPLAY_INPUT")
	if root == "" || input == "" {
		t.Skip("requires an explicit frozen source root and query input")
	}
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	var requests []struct {
		Name             string                            `json:"name"`
		WantDigest       string                            `json:"want_digest,omitempty"`
		WantStableDigest string                            `json:"want_stable_digest,omitempty"`
		ReadEdgesBelow   *int                              `json:"read_edges_below,omitempty"`
		Path             *toolscontract.PathContextRequest `json:"path,omitempty"`
		Routes           *toolscontract.RouteQueryRequest  `json:"routes,omitempty"`
		Flow             *toolscontract.FlowPathRequest    `json:"flow,omitempty"`
	}
	if err := json.Unmarshal(data, &requests); err != nil {
		t.Fatal(err)
	}
	session, err := OpenReadOnlySession(root, filepath.Join(root, "codeindex.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, request := range requests {
		t.Run(request.Name, func(t *testing.T) {
			start := time.Now()
			var result any
			err := session.WithService(t.Context(), func(service *Service) error {
				var queryErr error
				switch {
				case request.Path != nil:
					result, queryErr = service.QueryPathContext(t.Context(), *request.Path)
				case request.Routes != nil:
					result, queryErr = service.QueryRoutes(t.Context(), *request.Routes)
				case request.Flow != nil:
					result, queryErr = service.QueryFlowPaths(t.Context(), *request.Flow)
				default:
					t.Fatal("missing query request")
				}
				return queryErr
			})
			if err != nil {
				t.Fatal(err)
			}
			// A reopened backend deliberately has a new owner identity. Compare
			// every evidence field and work counter while excluding only that ID.
			switch value := result.(type) {
			case toolscontract.FlowPathResult:
				value.SnapshotIdentity = ""
				result = value
			case toolscontract.PathContextResult:
				value.Flow.SnapshotIdentity = ""
				result = value
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			digest := fmt.Sprintf("%x", sha256.Sum256(encoded))
			if request.WantDigest != "" && request.WantDigest != digest {
				t.Fatalf("result digest=%s, want %s", digest, request.WantDigest)
			}
			t.Logf("elapsed=%s sha256=%s result_bytes=%d", time.Since(start), digest, len(encoded))
			if flow, ok := result.(toolscontract.FlowPathResult); ok {
				readEdges := flow.Stats.ReadEdges
				// Reusing a projection changes actual read work, not path evidence.
				// Compare every other field, including all remaining work counters.
				flow.Stats.ReadEdges = 0
				stable, err := json.Marshal(flow)
				if err != nil {
					t.Fatal(err)
				}
				stableDigest := fmt.Sprintf("%x", sha256.Sum256(stable))
				if request.WantStableDigest != "" && request.WantStableDigest != stableDigest {
					t.Fatalf("stable result=%s, want %s", stableDigest, request.WantStableDigest)
				}
				if request.ReadEdgesBelow != nil && readEdges >= *request.ReadEdgesBelow {
					t.Fatalf("read_edges=%d, must be below %d", readEdges, *request.ReadEdgesBelow)
				}
				t.Logf("read_edges=%d stable_sha256=%s", readEdges, stableDigest)
			}
		})
	}
}
