package indexer

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/basetypes"
)

// TestRepositoryLocationLimits preserves independent policies for equal repo prefixes in different workspaces.
func TestRepositoryLocationLimits(t *testing.T) {
	var repos []RepoConfig
	graph := graph_memory.New()
	for index, workspace := range []string{"first", "second"} {
		cfg := DefaultConfig()
		cfg.ParserOptions.ValueFlowLimits.MaxValues = index + 1
		cfg.ParserOptions.MaxAsyncBindings = index + 2
		repos = append(repos, RepoConfig{Config: cfg, Precontext: &precontext.Context{Repo: precontext.RepoContext{WorkspaceID: workspace, RepoPrefix: "repo"}}})
		if err := graph.AddNodeContext(t.Context(), &basetypes.Node{ID: workspace, Kind: basetypes.KindFunction, WorkspaceID: workspace, RepoPrefix: "repo"}); err != nil {
			t.Fatal(err)
		}
	}
	resolve := repositoryLocationLimits(t.Context(), repos, graph)
	asyncLimits := repositoryAsyncLimits(t.Context(), repos, graph)
	for index, workspace := range []string{"first", "second", "missing"} {
		limits, err := resolve(workspace)
		if workspace == "missing" {
			if _, asyncErr := asyncLimits(workspace); asyncErr == nil {
				t.Fatal("unknown caller received another repository's async budget")
			}
			if err == nil {
				t.Fatal("unknown caller silently received another repository's policy")
			}
			continue
		}
		if err != nil || limits.MaxValues != index+1 || limits.MaxStates <= 0 {
			t.Fatalf("policy for %s=%+v error=%v", workspace, limits, err)
		}
		if actual, asyncErr := asyncLimits(workspace); asyncErr != nil || actual != index+2 {
			t.Fatalf("async budget for %s=%d error=%v", workspace, actual, asyncErr)
		}
	}
	repos[0].Config.ParserOptions.ValueFlowLimits.MaxValues = -1
	if _, err := repositoryLocationLimits(t.Context(), repos, graph)("first"); err == nil {
		t.Fatal("invalid configured policy was accepted")
	}
}
