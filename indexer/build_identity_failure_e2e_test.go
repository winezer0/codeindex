package indexer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

type identityFailureStore interface {
	graph_store.ContextGraphWriter
	AllNodesContext(context.Context) ([]*basetypes.Node, error)
}

func TestBuildIdentityFailurePreservesIndexedGraph(t *testing.T) {
	backends := []struct {
		name string
		open func(*testing.T) identityFailureStore
	}{
		{name: "memory", open: func(*testing.T) identityFailureStore { return graph_memory.New() }},
		{name: "sqlite", open: func(t *testing.T) identityFailureStore {
			store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			return store
		}},
	}
	for _, status := range []buildidentity.ResolutionStatus{buildidentity.ResolutionUnavailable, buildidentity.ResolutionAmbiguous, buildidentity.ResolutionInvalid} {
		for _, backend := range backends {
			t.Run(string(status)+"/"+backend.name, func(t *testing.T) {
				root := t.TempDir()
				writeIdentityFailureFixture(t, root)
				store := backend.open(t)
				registry := tsmgr.NewRegistry()
				registry.RegisterAll()
				config := DefaultConfig()
				config.WorkspaceID = "workspace"
				config.RepoPrefix = "repo"
				config.CrashIsolation = false
				config.EnableLSP = false
				config.SemanticEnrichmentEnabled = false
				config.BuildIdentityProvider = buildidentity.ResolutionProviderFunc(func(context.Context, buildidentity.Request) (buildidentity.Resolution, error) {
					return buildidentity.Resolution{Status: status, Message: "build model issue"}, nil
				})
				idx, err := New(store, registry, config, nil)
				if err != nil {
					t.Fatal(err)
				}
				result, err := idx.IndexCtx(t.Context(), root)
				if err != nil {
					t.Fatal(err)
				}
				if result.FileCount != 1 || len(result.FailedFiles) != 0 || result.NodeCount == 0 || result.EdgeCount == 0 {
					t.Fatalf("result = %+v", result)
				}
				code := diagnosticForResolutionStatus(status)
				if result.Quality.DiagnosticCounts[code] != 1 || result.Quality.FileStatuses[basetypes.StageStatusPartial] != 1 {
					t.Fatalf("quality = %+v", result.Quality)
				}
				nodes, err := store.AllNodesContext(t.Context())
				if err != nil || len(nodes) == 0 {
					t.Fatalf("nodes = %d, error = %v", len(nodes), err)
				}
			})
		}
	}
}

func diagnosticForResolutionStatus(status buildidentity.ResolutionStatus) string {
	switch status {
	case buildidentity.ResolutionAmbiguous:
		return basetypes.DiagnosticBuildIdentityAmbiguous
	case buildidentity.ResolutionInvalid:
		return basetypes.DiagnosticBuildIdentityInvalid
	default:
		return basetypes.DiagnosticBuildIdentityMissing
	}
}

func writeIdentityFailureFixture(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		"Service.csproj": `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><TargetFramework>net8.0</TargetFramework></PropertyGroup></Project>`,
		"Service.cs":     `internal class Service { internal void Run() { Work(); } private void Work() {} }`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
