package workspace

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// TestWorkspaceQueryPinBlocksReplacement covers the gap between endpoint resolution and flow execution.
func TestWorkspaceQueryPinBlocksReplacement(t *testing.T) {
	graph := graph_memory.New()
	if err := graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "n1", Name: "n1", Kind: basetypes.KindFunction}); err != nil {
		t.Fatal(err)
	}
	state := queryState(t, graph)
	ctx, unlock, err := state.PinProjectQueries(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() { once.Do(unlock) }
	defer release()
	var nodes []toolscontract.NodeInfo
	err = state.WithCodeIndexService(ctx, func(service *codequery.Service) error {
		result, err := service.QueryNodes(ctx, toolscontract.NodeCatalogRequest{})
		nodes = result.Nodes
		return err
	})
	if err != nil || len(nodes) != 1 || nodes[0].ID != "n1" {
		t.Fatalf("endpoints=%+v err=%v", nodes, err)
	}

	replaced := make(chan struct{})
	go func() {
		state.mu.Lock()
		state.prepared = nil
		state.mu.Unlock()
		close(replaced)
	}()
	// Wait for the pending writer so a recursive RLock would deterministically block.
	deadline := time.Now().Add(3 * time.Second)
	for state.mu.TryRLock() {
		state.mu.RUnlock()
		if time.Now().After(deadline) {
			t.Fatal("project replacement did not reach the workspace lock")
		}
		runtime.Gosched()
	}
	completed := make(chan error, 1)
	go func() {
		completed <- state.WithConnectionService(ctx, func(reader *codequery.Service, connection ProjectView) error {
			if connection.Root != state.root || !connection.Ready {
				return errors.New("pinned metadata changed")
			}
			result, err := reader.QueryFlowNeighborhood(ctx, toolscontract.FlowNeighborhoodRequest{
				RootIDs: []string{nodes[0].ID}, Direction: toolscontract.FlowDirectionForward,
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall},
			})
			if err == nil && len(result.Nodes) == 0 {
				return errors.New("pinned owner lost the resolved endpoint")
			}
			return err
		})
	}()
	select {
	case err := <-completed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		release()
		<-completed
		t.Fatal("pinned query deadlocked behind project replacement")
	}
	select {
	case <-replaced:
		t.Fatal("project changed before the request released its owner")
	default:
	}
	release()
	select {
	case <-replaced:
	case <-time.After(3 * time.Second):
		t.Fatal("project replacement remained blocked after request completion")
	}
}

// TestWorkspaceQueryPinBoundaries keeps absent, cancelled and unrelated workspace leases explicit.
func TestWorkspaceQueryPinBoundaries(t *testing.T) {
	state := &State{}
	if _, _, err := state.PinProjectQueries(t.Context()); !errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
		t.Fatalf("missing owner=%v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := state.PinProjectQueries(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled pin=%v", err)
	}
	other := &State{}
	foreign := context.WithValue(t.Context(), workspaceQueryKey{}, workspaceQueryLease{state: other, index: &graphapp.PreparedIndex{}})
	if err := state.WithPreparedIndex(foreign, func(*graphapp.PreparedIndex) error {
		t.Fatal("foreign workspace owner admitted")
		return nil
	}); !errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
		t.Fatalf("foreign lease=%v", err)
	}
}
