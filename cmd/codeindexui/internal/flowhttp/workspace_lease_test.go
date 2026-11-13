package flowhttp

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

// TestHTTPFlowKeepsPinnedWorkspace covers the HTTP-to-native bridge during project replacement.
func TestHTTPFlowKeepsPinnedWorkspace(t *testing.T) {
	state := webQueryServer(t, &httpfixture.RouteProvider{}).state
	ctx, unlock, err := state.PinProjectQueries(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() { once.Do(unlock) }
	defer release()
	request := httptest.NewRequest(http.MethodGet, "/api/codegraph/flow/callees?root_ids=n1", nil).WithContext(ctx)
	nodes, err := resolveFlowNodes(request, state, []string{"n1"})
	if err != nil || len(nodes) != 1 || nodes[0].ID != "n1" {
		t.Fatalf("endpoints=%+v err=%v", nodes, err)
	}
	closing := make(chan struct{})
	closed := make(chan error, 1)
	go func() { close(closing); closed <- testState(state).CloseProject() }()
	<-closing
	select {
	case err := <-closed:
		t.Fatalf("project replacement escaped the pinned HTTP request: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	done := make(chan error, 1)
	go func() {
		done <- withNativeFlow(ctx, state, func(resources nativeFlowResources) error {
			return resources.read(ctx, func(reader nativeFlowReader) error {
				result, err := reader.QueryFlowNeighborhood(ctx, toolscontract.FlowNeighborhoodRequest{
					RootIDs: []string{nodes[0].ID}, Direction: toolscontract.FlowDirectionForward,
					FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall},
				})
				if err == nil && (len(result.Nodes) == 0 || result.Nodes[0].ID != nodes[0].ID) {
					t.Error("flow lost the pinned endpoint")
				}
				return err
			})
		})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP flow deadlocked behind project replacement")
	}
	release()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("project replacement remained blocked after HTTP query completion")
	}
}
