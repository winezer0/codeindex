package indexer_test

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext"
	resolverpipeline "github.com/winezer0/codeindex/resolver/pipeline"
)

// storageBenchmarkConfig fixes workers and optional providers for comparable storage baselines.
func storageBenchmarkConfig() indexer.IndexConfig {
	cfg := indexer.DefaultConfig()
	cfg.MaxWorkers = 1
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableSemanticPhase = false
	cfg.RouteMapMode = "off"
	cfg.WorkspaceID = "storage-baseline"
	cfg.RepoPrefix = "repo"
	return cfg
}

// storageBenchmarkFixture copies Git-enumerated source files, excluding generated databases and caches.
func storageBenchmarkFixture(b *testing.B) string {
	b.Helper()
	root := b.TempDir()
	source := filepath.Join("..", "..", "vulndemo", "others", "go-sec-code")
	entries, err := exec.CommandContext(b.Context(), "git", "-C", source, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ".").Output()
	if err != nil {
		b.Fatal(err)
	}
	for _, entry := range bytes.Split(entries, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		rel := string(entry)
		if !fs.ValidPath(rel) || strings.ContainsRune(rel, '\\') || filepath.VolumeName(rel) != "" {
			b.Fatalf("invalid storage fixture path %q", rel)
		}
		content, err := os.ReadFile(filepath.Join(source, filepath.FromSlash(rel)))
		if err != nil {
			b.Fatal(err)
		}
		target := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(target, content, 0644); err != nil {
			b.Fatal(err)
		}
	}
	return root
}

// BenchmarkStoragePipeline measures full indexing, complete resolver, incremental update and deletion.
func BenchmarkStoragePipeline(b *testing.B) {
	for _, operation := range []string{"full", "resolver", "incremental", "delete", "multi_repo"} {
		b.Run(operation, func(b *testing.B) {
			root := storageBenchmarkFixture(b)
			cfg := storageBenchmarkConfig()
			b.ReportAllocs()
			for iteration := 0; iteration < b.N; iteration++ {
				b.StopTimer()
				s, err := graph_sqlite.Open(filepath.Join(b.TempDir(), "graph.sqlite"))
				if err != nil {
					b.Fatal(err)
				}
				idx, err := indexer.New(s, indexer.NewRegistry(), cfg, nil)
				if err != nil {
					b.Fatal(err)
				}
				if operation != "full" && operation != "multi_repo" {
					if _, err = idx.IndexCtx(b.Context(), root); err != nil {
						b.Fatal(err)
					}
				}
				path := filepath.Join(root, "pkg", "router.go")
				var original []byte
				if operation == "incremental" || operation == "delete" {
					original, err = os.ReadFile(path)
					if err != nil {
						b.Fatal(err)
					}
					if operation == "delete" {
						err = os.Remove(path)
					} else {
						err = os.WriteFile(path, append(append([]byte{}, original...), '\n'), 0644)
					}
					if err != nil {
						b.Fatal(err)
					}
				}
				var repos []indexer.RepoConfig
				if operation == "multi_repo" {
					for _, prefix := range []string{"repo-a", "repo-b"} {
						pc := precontext.Scan(precontext.ScanInput{RootPath: root, RepoPrefix: prefix, WorkspaceID: cfg.WorkspaceID})
						repos = append(repos, indexer.RepoConfig{Precontext: pc, Config: cfg})
					}
				}
				b.StartTimer()
				switch operation {
				case "full":
					_, err = idx.IndexCtx(b.Context(), root)
				case "resolver":
					_, err = resolverpipeline.Run(resolverpipeline.Input{Context: b.Context(), Graph: s})
				case "incremental", "delete":
					_, err = idx.ReindexFilesContext(b.Context(), root, []string{"pkg/router.go"})
				case "multi_repo":
					multi := indexer.NewMultiIndexer(s, indexer.NewRegistry(), nil)
					multi.RegisterWorkspace(cfg.WorkspaceID, []string{"repo-a", "repo-b"})
					_, err = multi.IndexAll(b.Context(), repos)
				}
				b.StopTimer()
				if err != nil {
					b.Fatal(err)
				}
				if err = graph_store.AuditGraphContext(b.Context(), s); err != nil {
					b.Fatal(err)
				}
				if len(original) > 0 {
					if err = os.WriteFile(path, original, 0644); err != nil {
						b.Fatal(err)
					}
				}
				if err = idx.Close(); err != nil {
					b.Fatal(err)
				}
				if err = s.Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
