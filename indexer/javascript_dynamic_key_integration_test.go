package indexer_test

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestJavaScriptDynamicKeyEvidencePersists checks uncertain and literal keys after Phase 3.
func TestJavaScriptDynamicKeyEvidencePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/javascript", DefaultConfig())
	want := map[int]struct {
		key  string
		kind basetypes.DynamicKeyKind
	}{
		2: {"key", basetypes.DynamicKeyUnknown},
		3: {"go", basetypes.DynamicKeyLiteral},
	}
	seen := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.SourceFile != "Flow.js" {
			continue
		}
		expected, ok := want[edge.Line]
		if !ok {
			continue
		}
		fact := dynamicdispatch.FactFromEdge(edge)
		if fact.Key != expected.key || fact.KeyKind != expected.kind || !basetypes.IsUnresolvedTarget(edge.To) || edge.SourceCol != 3 {
			t.Errorf("line %d dynamic call = %#v; fact = %+v", edge.Line, edge, fact)
		}
		seen[edge.Line] = true
	}
	for line := range want {
		if !seen[line] {
			t.Errorf("missing dynamic call on line %d", line)
		}
	}
}

// TestJavaScriptCallableFactsMatchAcrossBackends checks Phase 3 storage parity.
func TestJavaScriptCallableFactsMatchAcrossBackends(t *testing.T) {
	actual := map[string][]string{}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.Store = graph_memory.New()
			if backend == "sqlite" {
				disk, err := graph_sqlite.Open(":memory:")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := disk.Close(); err != nil {
						t.Error(err)
					}
				})
				store = disk
			}
			cfg := indexer.DefaultConfig()
			cfg.ParserOptions = pipeline.FullValueFlowOptions()
			cfg.EnableLSP, cfg.EnableSCIP, cfg.EnableTSTypes = false, false, false
			cfg.CrashIsolation = false
			registry := tsmgr.NewRegistry()
			registry.RegisterAll()
			idx, err := indexer.New(store, registry, cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := idx.Close(); err != nil {
					t.Error(err)
				}
			})
			if _, err := idx.IndexCtx(t.Context(), otherFixturePath("receiver-flow/javascript")); err != nil {
				t.Fatal(err)
			}
			for _, edge := range graph_testutil.AllEdges(t, context.Background(), store) {
				if edge == nil || edge.SourceFile != "Flow.js" {
					continue
				}
				if edge.Line == 9 && (edge.Kind == basetypes.EdgeCalls || edge.Kind == basetypes.EdgeArgOf) ||
					edge.Line == 11 && edge.Kind == basetypes.EdgeInstantiates {
					actual[backend] = append(actual[backend], fmt.Sprintf("%d:%d:%s:%s:%s:%v", edge.Line, edge.SourceCol, edge.Kind, edge.From, edge.To, edge.ArgCount))
				}
			}
			sort.Strings(actual[backend])
			if len(actual[backend]) != 3 {
				t.Errorf("persisted callable facts = %v, want three", actual[backend])
			}
		})
	}
	if !slices.Equal(actual["memory"], actual["sqlite"]) {
		t.Errorf("memory=%v sqlite=%v", actual["memory"], actual["sqlite"])
	}
}

// TestJavaScriptArrowAndConstructorFactsPersist checks callable and arity facts after Phase 3.
func TestJavaScriptArrowAndConstructorFactsPersist(t *testing.T) {
	for _, mode := range []struct {
		name    string
		options pipeline.ExtractOptions
	}{
		{name: "default", options: pipeline.DefaultExtractOptions()},
		{name: "full_only", options: func() pipeline.ExtractOptions {
			opts := pipeline.FullValueFlowOptions()
			opts.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
			return opts
		}()},
	} {
		t.Run(mode.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.ParserOptions = mode.options
			graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/javascript", cfg)
			var arrowParam, sinkParam, sinkID string
			for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
				if node == nil {
					continue
				}
				if node.Kind == basetypes.KindParam && node.Name == "value" && node.StartLine == 9 {
					arrowParam = node.ID
				}
				if node.Kind == basetypes.KindParam && node.Name == "value" && node.StartLine == 8 {
					sinkParam = node.ID
				}
				if node.Kind == basetypes.KindFunction && node.Name == "sink" {
					sinkID = node.ID
				}
			}
			if arrowParam == "" || sinkParam == "" || sinkID == "" {
				t.Fatalf("missing arrow/sink nodes: %q %q %q", arrowParam, sinkParam, sinkID)
			}
			arg, construct := 0, 0
			for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
				if edge == nil || edge.SourceFile != "Flow.js" {
					continue
				}
				if edge.Kind == basetypes.EdgeArgOf && edge.Line == 9 && edge.From == arrowParam && edge.To == sinkParam {
					arg++
					if edge.SourceCol != 23 || edge.Meta[basetypes.MetaArgIndex] != 1 {
						t.Errorf("arrow argument = %#v", edge)
					}
				}
				if edge.Kind == basetypes.EdgeInstantiates && edge.Line == 11 && basetypes.ToNodeFromID(edge.To).Name == "Box" {
					construct++
					if edge.SourceCol != 29 || edge.ArgCount == nil || !edge.ArgCount.Contains(0) || edge.ArgCount.Contains(1) {
						t.Errorf("zero-argument constructor = %#v", edge)
					}
				}
			}
			if arg != 1 || construct != 1 {
				t.Errorf("arrow argument/constructor = %d/%d", arg, construct)
			}
		})
	}
}

// TestJavaScriptRequireDestructuringPersists checks named CommonJS bindings.
func TestJavaScriptRequireDestructuringPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/javascript", DefaultConfig())
	files := graph_testutil.FileNodes(t, context.Background(), graph, "Flow.js")
	var file *basetypes.Node
	for _, node := range files {
		if node != nil && node.Kind == basetypes.KindFile {
			file = node
			break
		}
	}
	if file == nil {
		t.Fatal("missing Flow.js file node")
	}
	reader := any(graph).(graph_store.ScopedImportBindingReader)
	codeScope := scope.CodeScope{WorkspaceID: file.WorkspaceID, RepoPrefix: file.RepoPrefix, ProjectID: file.ProjectID, ScopeID: file.ScopeID}
	for local, imported := range map[string]string{"read": "readFile", "writeFile": "writeFile"} {
		binding, found, err := reader.FindImportBindingInScopeContext(context.Background(), codeScope, "Flow.js", local)
		if err != nil {
			t.Fatal(err)
		}
		if !found || binding.ImportPath != "fs" || binding.ImportedName != imported || binding.BindingKind != basetypes.ImportBindingKindNamed || binding.StartLine != 5 {
			t.Errorf("binding %q = %+v, found=%v", local, binding, found)
		}
	}
}
