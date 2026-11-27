package indexprep

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprogress"
)

// TestProgressObservationPreservesPersistedGraph compares full persisted graph facts with progress off/on.
func TestProgressObservationPreservesPersistedGraph(t *testing.T) {
	source := t.TempDir()
	writeProgressFixture(t, source)
	config := progressFixtureConfig()

	without, withoutElapsed := buildProgressComparison(t, source, filepath.Join(t.TempDir(), "without.sqlite"), config, nil)
	var events []indexprogress.Event
	publisher := indexprogress.NewPublisher(func(event indexprogress.Event) { events = append(events, event) })
	with, withElapsed := buildProgressComparison(t, source, filepath.Join(t.TempDir(), "with.sqlite"), config, publisher)
	if without.hash != with.hash || without.nodes != with.nodes || without.edges != with.edges {
		t.Fatalf("observation changed graph output: off=%+v on=%+v", without, with)
	}
	if len(events) == 0 {
		t.Fatal("enabled observation emitted no progress events")
	}
	if !hasTerminalOperation(events, indexprogress.OperationAuditGraph) || !hasTerminalOperation(events, indexprogress.OperationCheckpoint) {
		t.Fatalf("final graph audit/checkpoint events missing: %+v", events)
	}
	t.Logf("progress on/off graph identical: nodes=%d edges=%d; elapsed off=%s on=%s", with.nodes, with.edges, withoutElapsed, withElapsed)
}

// BenchmarkProgressObserverIndexing measures callback overhead on the same small Go project.
func BenchmarkProgressObserverIndexing(b *testing.B) {
	root := b.TempDir()
	writeProgressFixture(b, root)
	config := progressFixtureConfig()
	for _, enabled := range []bool{false, true} {
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			outputRoot := b.TempDir()
			b.ResetTimer()
			for iteration := 0; iteration < b.N; iteration++ {
				request := DefaultRequest(root)
				request.OutputPath = filepath.Join(outputRoot, fmt.Sprintf("index-%d.sqlite", iteration))
				request.IndexConfig = config
				if enabled {
					request.IndexConfig.ProgressPublisher = indexprogress.NewPublisher(func(indexprogress.Event) {})
				}
				if _, err := Generate(b.Context(), request); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

type graphDigest struct {
	hash         [32]byte
	nodes, edges int
}

func buildProgressComparison(t *testing.T, root, output string, config indexer.IndexConfig, publisher *indexprogress.Publisher) (graphDigest, time.Duration) {
	t.Helper()
	request := DefaultRequest(root)
	request.OutputPath = output
	request.IndexConfig = config
	request.IndexConfig.ProgressPublisher = publisher
	started := time.Now()
	result, err := Generate(t.Context(), request)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatal(err)
	}
	store, err := graph_sqlite.OpenReadOnly(result.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	}()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		if edges[i].To != edges[j].To {
			return edges[i].To < edges[j].To
		}
		if edges[i].Kind != edges[j].Kind {
			return edges[i].Kind < edges[j].Kind
		}
		if edges[i].SourceFile != edges[j].SourceFile {
			return edges[i].SourceFile < edges[j].SourceFile
		}
		return edges[i].Line < edges[j].Line
	})
	payload, err := json.Marshal(struct {
		Nodes any
		Edges any
	}{nodes, edges})
	if err != nil {
		t.Fatal(err)
	}
	return graphDigest{hash: sha256.Sum256(payload), nodes: len(nodes), edges: len(edges)}, elapsed
}

func progressFixtureConfig() indexer.IndexConfig {
	config := indexer.DefaultConfig()
	config.MaxWorkers = 2
	config.CrashIsolation = false
	config.EnableLSP, config.EnableSCIP, config.EnableTSTypes = false, false, false
	config.EnableGoAnalysis, config.EnableStdlibCallableFallback, config.EnableSemanticPhase = false, false, false
	return config
}

func writeProgressFixture(tb testing.TB, root string) {
	tb.Helper()
	for name, content := range map[string]string{
		"go.mod":  "module example.com/progressfixture\n\ngo 1.22\n",
		"main.go": "package main\n\nfunc main() { handler(\"value\") }\n",
		"flow.go": "package main\n\nimport \"os/exec\"\n\nfunc handler(value string) { execute(value) }\nfunc execute(value string) { _ = exec.Command(value) }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
}

func hasTerminalOperation(events []indexprogress.Event, operation string) bool {
	for _, event := range events {
		if event.Operation == operation && (event.State == indexprogress.StateCompleted || event.State == indexprogress.StateFailed || event.State == indexprogress.StateCancelled) {
			return true
		}
	}
	return false
}
