package pipeline

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

func mustRun(t *testing.T, input Input) Result {
	t.Helper()
	got, err := Run(input)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
func mustRunCrossRepoFinalize(t *testing.T, input Input) Result {
	t.Helper()
	got, err := RunCrossRepoFinalize(input)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
func TestRunResolvesUnresolvedCall(t *testing.T) {
	const unresolvedCallCount = 64

	g := graph_memory.New()
	ctx := context.Background()
	if err := g.AddNodeContext(ctx, &basetypes.Node{ID: "target", Kind: basetypes.KindFunction, Name: "doStuff", FilePath: "b.go"}); err != nil {
		t.Fatal(err)
	}
	to := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "doStuff", IsResolved: false}.ToNodeID()
	callerIDs := make([]string, 0, unresolvedCallCount)
	for i := 0; i < unresolvedCallCount; i++ {
		callerID := fmt.Sprintf("caller-%d", i)
		callerIDs = append(callerIDs, callerID)
		if err := g.AddNodeContext(ctx, &basetypes.Node{ID: callerID, Kind: basetypes.KindFunction, Name: "Caller", FilePath: "a.go"}); err != nil {
			t.Fatalf("add caller %s: %v", callerID, err)
		}
		if err := g.AddEdgeContext(ctx, &basetypes.Edge{From: callerID, To: to, Kind: basetypes.EdgeCalls}); err != nil {
			t.Fatalf("add unresolved call for %s: %v", callerID, err)
		}
	}
	result := mustRun(t, Input{Context: ctx, Graph: g})
	if result.Resolver == nil {
		t.Fatal("resolver was not returned")
	}
	if result.Resolution.Edges != unresolvedCallCount || result.Resolution.CandidateEdges != unresolvedCallCount {
		t.Fatalf("resolution metrics = %#v", result.Resolution)
	}
	if result.PipelineDuration <= 0 || result.PipelineDuration < result.Resolution.ResolutionDuration {
		t.Fatalf("duration metrics = pipeline %s, resolution %s", result.PipelineDuration, result.Resolution.ResolutionDuration)
	}
	for _, callerID := range callerIDs {
		edges := graph_testutil.OutEdges(t, ctx, g, callerID)
		if len(edges) != 1 || !basetypes.IsUnresolvedTarget(edges[0].To) {
			t.Fatalf("call edges for %s = %+v, want one unresolved boundary", callerID, edges)
		}
		if edges[0].Meta[basetypes.MetaCandidateEvidence] == nil {
			t.Fatalf("call edge for %s lacks candidate evidence: %#v", callerID, edges[0].Meta)
		}
	}
}

// TestRunFiltersLanguageBuiltinAndReportsStats requires complete absence evidence before filtering.
func TestRunFiltersLanguageBuiltinAndReportsStats(t *testing.T) {
	for _, tc := range []struct {
		name            string
		facts, complete bool
		filtered        int
	}{{"complete", true, true, 1}, {"missing", false, false, 0}, {"incomplete", true, false, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			g := graph_memory.New()
			ctx := t.Context()
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.py", Language: basetypes.LanguagePython}
			call := &basetypes.Edge{
				From: "caller",
				To:   basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "print", Language: basetypes.LanguagePython}.ToNodeID(),
				Kind: basetypes.EdgeCalls, SourceFile: "main.py", Line: 3, SourceCol: 1,
			}
			if tc.facts {
				facts := lexical.NewBuilder(basetypes.LexicalPosition{Line: 1, Column: 1}, basetypes.LexicalPosition{Line: 10, Column: 1})
				facts.Snapshot.Complete = tc.complete
				wire, err := lexical.Encode(facts.Snapshot)
				if err != nil {
					t.Fatal(err)
				}
				file := &basetypes.Node{ID: "file", Kind: basetypes.KindFile, FilePath: caller.FilePath, Language: caller.Language, Meta: map[string]any{basetypes.MetaLexicalSnapshot: wire}}
				if err := g.AddNodeContext(ctx, file); err != nil {
					t.Fatal(err)
				}
			}
			if err := g.AddNodeContext(ctx, caller); err != nil {
				t.Fatal(err)
			}
			if err := g.AddEdgeContext(ctx, call); err != nil {
				t.Fatal(err)
			}
			result := mustRun(t, Input{Context: ctx, Graph: g})
			if result.CallFilter.FilteredCallsTotal != tc.filtered || result.CallFilter.FilteredCallsByRule["python-builtins-console-output"] != tc.filtered {
				t.Fatalf("call filter stats = %#v", result.CallFilter)
			}
			edges := graph_testutil.OutEdges(t, ctx, g, "caller")
			if len(edges) != 1-tc.filtered {
				t.Fatalf("filtered edges = %#v", edges)
			}
			if tc.filtered == 0 && (edges[0].Meta[basetypes.MetaLexicalState] != basetypes.LexicalUnknown || !basetypes.IsUnresolvedTarget(edges[0].To)) {
				t.Fatalf("uncertain call was promoted: %#v", edges[0])
			}
		})
	}
}

// TestRunRebindsSyntheticFactoryReceiver verifies late receiver binding after external-call synthesis.
func TestRunRebindsSyntheticFactoryReceiver(t *testing.T) {
	g := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "handler.go", PkgName: "unsafe"}
	db := &basetypes.Node{ID: "db", Kind: basetypes.KindLocal, Name: "db", FilePath: "handler.go", PkgName: "unsafe", StartLine: 12, Language: basetypes.LanguageGo}
	open := &basetypes.Node{ID: "open", Kind: basetypes.KindFunction, Name: "Open", PkgName: "database/sql", Language: basetypes.LanguageGo, ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal}
	query := &basetypes.Node{Kind: basetypes.KindMethod, Name: "QueryContext", PkgName: "unsafe", Language: basetypes.LanguageGo, ResolutionState: basetypes.ResolutionMissing, Meta: map[string]any{basetypes.MetaSynthetic: true}}
	query.ID = query.InitNodeID()
	call := &basetypes.Edge{From: caller.ID, To: query.ID, Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 22, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaReceiver: "db"}}
	g.AddBatchContext(context.Background(),
		[]*basetypes.Node{caller, db, open, query},
		[]*basetypes.Edge{
			{From: db.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "handler.go", Line: 12},
			{From: open.ID, To: db.ID, Kind: basetypes.EdgeReturnsTo, SourceFile: "handler.go", Line: 12},
			call,
		},
	)
	mustRun(t, Input{Context: context.Background(), Graph: g})
	resolved := graph_testutil.Node(t, context.Background(), g, graph_testutil.OutEdges(t, context.Background(), g, caller.ID)[0].To)
	if resolved == nil || resolved.QualName != "database/sql.DB.QueryContext" {
		t.Fatalf("receiver target = %#v, want database/sql.DB.QueryContext", resolved)
	}
}
func TestRunCrossRepoFinalizeResolvesCrossRepoCall(t *testing.T) {
	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", PkgName: "repo_a", WorkspaceID: "ws"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", PkgName: "repo_b", WorkspaceID: "ws"})
	edge := &basetypes.Edge{
		From: "repo_b/pkg.Caller",
		To:   basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeCalls,
	}
	g.AddEdgeContext(context.Background(), edge)
	result := mustRunCrossRepoFinalize(t, Input{Context: context.Background(), Graph: g})
	if result.Resolver != nil {
		t.Fatal("global finalize must not create local resolver")
	}
	if result.Resolution.Edges != 1 || result.Resolution.CrossRepoCandidateEdges != 1 {
		t.Fatalf("cross-repository resolution metrics = %#v", result.Resolution)
	}
	if !basetypes.IsUnresolvedTarget(edge.To) {
		t.Fatalf("cross-repo edge target = %q, want unresolved boundary", edge.To)
	}
	if edge.Meta[basetypes.MetaCandidateEvidence] == nil {
		t.Fatalf("cross-repo edge lacks candidate evidence: %#v", edge.Meta)
	}
}
func TestRunCrossRepoFinalizeDoesNotRunLocalResolverPasses(t *testing.T) {
	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "a.go"})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "caller", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Missing", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls})
	result := mustRunCrossRepoFinalize(t, Input{Context: context.Background(), Graph: g})
	if result.Resolver != nil {
		t.Fatal("global finalize must not create local resolver")
	}
	if len(graph_testutil.AllNodes(t, context.Background(), g)) != 1 {
		t.Fatalf("node count = %d, want 1", len(graph_testutil.AllNodes(t, context.Background(), g)))
	}
}

func TestNormalizeFinalEdgeQualityRepairsContradictoryState(t *testing.T) {
	g := graph_memory.New()
	ctx := context.Background()
	caller := &basetypes.Node{Kind: basetypes.KindFunction, Name: "caller"}
	target := &basetypes.Node{Kind: basetypes.KindFunction, Name: "target"}
	caller.InitNodeID()
	target.InitNodeID()
	if err := g.AddNodeContext(ctx, caller); err != nil {
		t.Fatal(err)
	}
	if err := g.AddNodeContext(ctx, target); err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved, Meta: map[string]any{basetypes.MetaResolverReason: basetypes.ResolverReasonUnresolvedTarget}}
	if err := g.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if err := normalizeFinalEdgeQuality(ctx, g); err != nil {
		t.Fatal(err)
	}
	if edge.ResolutionState != basetypes.ResolutionResolved || edge.Meta[basetypes.MetaResolverReason] != nil {
		t.Fatalf("normalized edge = %#v", edge)
	}
}

func TestNormalizeFinalEdgeQualityDoesNotPromoteCandidateTarget(t *testing.T) {
	g := graph_memory.New()
	ctx := context.Background()
	caller := &basetypes.Node{Kind: basetypes.KindFunction, Name: "caller"}
	target := &basetypes.Node{Kind: basetypes.KindFunction, Name: "candidate", Meta: map[string]any{basetypes.MetaCandidate: true}}
	caller.InitNodeID()
	target.InitNodeID()
	if err := g.AddNodeContext(ctx, caller); err != nil {
		t.Fatal(err)
	}
	if err := g.AddNodeContext(ctx, target); err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved}
	if err := g.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if err := normalizeFinalEdgeQuality(ctx, g); err != nil {
		t.Fatal(err)
	}
	if edge.ResolutionState != basetypes.ResolutionUnresolved {
		t.Fatalf("candidate target was promoted: %#v", edge)
	}
}

func TestNormalizeFinalEdgeQualityDoesNotPromoteIncompatibleTarget(t *testing.T) {
	g := graph_memory.New()
	ctx := context.Background()
	caller := &basetypes.Node{Kind: basetypes.KindFunction, Name: "caller"}
	target := &basetypes.Node{Kind: basetypes.KindField, Name: "field"}
	caller.InitNodeID()
	target.InitNodeID()
	if err := g.AddNodeContext(ctx, caller); err != nil {
		t.Fatal(err)
	}
	if err := g.AddNodeContext(ctx, target); err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved}
	if err := g.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if err := normalizeFinalEdgeQuality(ctx, g); err != nil {
		t.Fatal(err)
	}
	if edge.ResolutionState != basetypes.ResolutionUnresolved {
		t.Fatalf("incompatible target was promoted: %#v", edge)
	}
}
