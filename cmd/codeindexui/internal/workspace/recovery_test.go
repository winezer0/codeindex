package workspace

import (
	"context"
	"errors"
	"testing"

	graphapp "github.com/winezer0/codeindex/projectindex"
	"github.com/winezer0/codeindex/projectindex/indexpath"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

func TestRecoveryReplacesDetachedQueryOwner(t *testing.T) {
	root := t.TempDir()
	webtest.WriteMinimalWorkspaceIndex(t, root)
	state := newTestWorkspaceState(t)
	t.Cleanup(func() {
		if err := state.CloseProject(); err != nil {
			t.Error(err)
		}
	})
	if err := state.Open(t.Context(), root, true, false); err != nil {
		t.Fatal(err)
	}
	previous := state.prepared
	checkpoint := state.projectConnectionSnapshot(previous.Path)
	if checkpoint == nil {
		t.Fatal("missing connection checkpoint")
	}
	closeDetached := state.detachIndexForRebuild(previous.Path)
	if closeDetached == nil {
		t.Fatal("missing detached owner")
	}
	if err := closeDetached(); err != nil {
		t.Fatal(err)
	}
	if err := state.WithCodeIndexService(t.Context(), func(*codequery.Service) error { return nil }); !errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
		t.Fatalf("detached query = %v", err)
	}
	if err := previous.Queries.WithService(t.Context(), func(*codequery.Service) error { return nil }); err == nil {
		t.Fatal("detached session is still usable")
	}
	if err := state.restoreProjectConnection(*checkpoint); err != nil {
		t.Fatal(err)
	}
	if state.prepared == nil || state.prepared == previous {
		t.Fatal("recovery did not publish a new owner")
	}
	if err := state.WithCodeIndexService(t.Context(), func(*codequery.Service) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

type failingProjectIndex struct{ cause error }

func (f failingProjectIndex) PrepareProject(ctx context.Context, request graphapp.ProjectRequest) (graphapp.ProjectResult, error) {
	if err := request.BeforeMutation(indexpath.Path(request.InputPath, request.IncludeTestFiles)); err != nil {
		return graphapp.ProjectResult{}, err
	}
	return graphapp.ProjectResult{}, f.cause
}

func TestFailedMutationRestoresQueryOwner(t *testing.T) {
	root := t.TempDir()
	webtest.WriteMinimalWorkspaceIndex(t, root)
	state := newTestWorkspaceState(t)
	t.Cleanup(func() { _ = state.CloseProject() })
	if err := state.Open(t.Context(), root, true, false); err != nil {
		t.Fatal(err)
	}
	previous := state.prepared
	failure := errors.New("index generation failed")
	state.projectIndexes = failingProjectIndex{cause: failure}
	if err := state.OpenProject(t.Context(), OpenOptions{Root: root, Action: IndexActionRebuild}, nil); !errors.Is(err, failure) {
		t.Fatalf("error = %v", err)
	}
	if !state.Ready() || state.prepared == previous {
		t.Fatal("failed task did not restore a fresh query owner")
	}
	if err := state.WithCodeIndexService(t.Context(), func(*codequery.Service) error { return nil }); err != nil {
		t.Fatal(err)
	}
}
