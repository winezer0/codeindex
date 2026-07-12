package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveAll_InternalCall(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkg/a.go", Kind: basetypes.KindFile, Name: "a.go", FilePath: "pkg/a.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "pkg/b.go", Kind: basetypes.KindFile, Name: "b.go", FilePath: "pkg/b.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "pkg/a.go::Foo", Kind: basetypes.KindFunction, Name: "Foo", FilePath: "pkg/a.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "pkg/b.go::Bar", Kind: basetypes.KindFunction, Name: "Bar", FilePath: "pkg/b.go", Language: "go"})

	// Foo calls Bar (unresolved).
	callEdge := &basetypes.Edge{From: "pkg/a.go::Foo", To: "UNRS::Bar", Kind: basetypes.EdgeCalls, SourceFile: "pkg/a.go", Line: 5}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/b.go::Bar", callEdge.To)
}

func TestResolveAll_ExternalImport(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", Language: "go"})

	importEdge := &basetypes.Edge{From: "main.go", To: "UNRS::import::fmt", Kind: basetypes.EdgeImports, SourceFile: "main.go", Line: 3}
	g.AddEdge(importEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.External)
	assert.Equal(t, "UNRS::[import]::[fmt]::[]::[-1]::[-1]::[PkgName:fmt]::[Source:ext]", importEdge.To)
}

func TestResolveAll_MethodCall(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkg/a.go", Kind: basetypes.KindFile, Name: "a.go", FilePath: "pkg/a.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/a.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "pkg/b.go::Server.Start", Kind: basetypes.KindMethod, Name: "Start", FilePath: "pkg/b.go", Language: "go"})

	callEdge := &basetypes.Edge{From: "pkg/a.go::Caller", To: "UNRS::*.Start", Kind: basetypes.EdgeCalls, SourceFile: "pkg/a.go", Line: 10}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/b.go::Server.Start", callEdge.To)
}

func TestResolveAll_Unresolvable(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "a.go::Foo", Kind: basetypes.KindFunction, Name: "Foo", FilePath: "a.go", Language: "go"})

	callEdge := &basetypes.Edge{From: "a.go::Foo", To: "UNRS::NonExistent", Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 5}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Unresolved)
}

// Stdlib classification: Go stdlib paths have no dot in the first
// segment ("fmt", "encoding/json"), and extern:: edges for them get a
// `std::` prefix after resolution.
func TestResolveAll_ExternStdlib(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "a.go", Kind: basetypes.KindFile, Name: "a.go", FilePath: "a.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "a.go", Language: "go"})

	callEdge := &basetypes.Edge{
		From: "a.go::Caller", To: "UNRS::extern::encoding/json::NewEncoder",
		Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 5,
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.External)
	assert.Equal(t, "UNRS::[function]::[NewEncoder]::[]::[-1]::[-1]::[PkgName:encoding/json]::[Language:go]::[Source:std]", callEdge.To)
}

// Third-party module paths always carry a dot in the first segment
// (github.com/..., golang.org/...) and resolve to a `dep::` stub.
func TestResolveAll_ExternDep(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "a.go", Kind: basetypes.KindFile, Name: "a.go", FilePath: "a.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "a.go", Language: "go"})

	callEdge := &basetypes.Edge{
		From: "a.go::Caller", To: "UNRS::extern::github.com/pkg/errors::Wrap",
		Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 5,
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.External)
	assert.Equal(t, "UNRS::[function]::[Wrap]::[]::[-1]::[-1]::[PkgName:github.com/pkg/errors]::[Language:go]::[Source:ext]", callEdge.To)
}

// A TypeScript selector call into a String built-in (`.startsWith`) has
// no in-graph target, but we classify it rather than mark it unresolved
// — flow traces render `builtin (js · string)` instead of plain
// `unresolved`.
func TestResolveAll_BuiltinFromTS(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "src/foo.ts", Kind: basetypes.KindFile, Name: "foo.ts", FilePath: "src/foo.ts", Language: "typescript"})
	g.AddNode(&basetypes.Node{ID: "src/foo.ts::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "src/foo.ts", Language: "typescript"})

	callEdge := &basetypes.Edge{
		From: "src/foo.ts::Caller", To: "UNRS::*.startsWith",
		Kind: basetypes.EdgeCalls, SourceFile: "src/foo.ts", Line: 5,
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.External)
	assert.Equal(t, "NODE::[builtin]::[startsWith]::[]::[0]::[0]::[PkgName:string]::[Language:ts]::[Source:std]", callEdge.To)
}

// Python `list.append` — verifies the py classifier branch.
func TestResolveAll_BuiltinFromPython(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "a.py", Kind: basetypes.KindFile, Name: "a.py", FilePath: "a.py", Language: "python"})
	g.AddNode(&basetypes.Node{ID: "a.py::caller", Kind: basetypes.KindFunction, Name: "caller", FilePath: "a.py", Language: "python"})

	callEdge := &basetypes.Edge{
		From: "a.py::caller", To: "UNRS::*.append",
		Kind: basetypes.EdgeCalls, SourceFile: "a.py", Line: 2,
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.External)
	assert.Equal(t, "NODE::[builtin]::[append]::[]::[0]::[0]::[PkgName:list]::[Language:py]::[Source:std]", callEdge.To)
}

// Unknown method on a known language still falls through to Unresolved
// — the classifier is not a catch-all.
func TestResolveAll_UnknownBuiltinStaysUnresolved(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "src/foo.ts", Kind: basetypes.KindFile, Name: "foo.ts", FilePath: "src/foo.ts", Language: "typescript"})
	g.AddNode(&basetypes.Node{ID: "src/foo.ts::caller", Kind: basetypes.KindFunction, Name: "caller", FilePath: "src/foo.ts", Language: "typescript"})

	callEdge := &basetypes.Edge{
		From: "src/foo.ts::caller", To: "UNRS::*.mySuperObscureThing",
		Kind: basetypes.EdgeCalls, SourceFile: "src/foo.ts", Line: 2,
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Unresolved)
}

// When the referenced symbol is actually indexed (e.g. another repo in
// a multi-repo setup), the extern edge rewires to the real node.
func TestResolveAll_ExternResolvesToIndexedSymbol(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "consumer/main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "consumer/main.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "consumer/main.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "consumer/main.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "mylib/pkg/pkg.go", Kind: basetypes.KindFile, Name: "pkg.go", FilePath: "mylib/pkg/pkg.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "mylib/pkg/pkg.go::DoThing", Kind: basetypes.KindFunction, Name: "DoThing", FilePath: "mylib/pkg/pkg.go", Language: "go"})

	callEdge := &basetypes.Edge{
		From: "consumer/main.go::Caller", To: "UNRS::extern::mylib/pkg::DoThing",
		Kind: basetypes.EdgeCalls, SourceFile: "consumer/main.go", Line: 5,
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "mylib/pkg/pkg.go::DoThing", callEdge.To)
}

func TestInferImplements(t *testing.T) {
	g := graph_memory.New()

	// Interface with two methods.
	g.AddNode(&basetypes.Node{
		ID: "pkg/store.go::Repository", Kind: basetypes.KindInterface, Name: "Repository",
		FilePath: "pkg/store.go", Language: "go", StartLine: 1,
		Meta: map[string]any{"methods": []string{"FindByID", "Save"}},
	})

	// Type that satisfies the interface.
	g.AddNode(&basetypes.Node{
		ID: "pkg/db.go::SQLRepo", Kind: basetypes.KindType, Name: "SQLRepo",
		FilePath: "pkg/db.go", Language: "go", StartLine: 1,
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/db.go::SQLRepo.FindByID", Kind: basetypes.KindMethod, Name: "FindByID",
		FilePath: "pkg/db.go", Language: "go", StartLine: 5,
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/db.go::SQLRepo.Save", Kind: basetypes.KindMethod, Name: "Save",
		FilePath: "pkg/db.go", Language: "go", StartLine: 10,
	})
	g.AddEdge(&basetypes.Edge{From: "pkg/db.go::SQLRepo.FindByID", To: "pkg/db.go::SQLRepo", Kind: basetypes.EdgeMemberOf, SourceFile: "pkg/db.go", Line: 5})
	g.AddEdge(&basetypes.Edge{From: "pkg/db.go::SQLRepo.Save", To: "pkg/db.go::SQLRepo", Kind: basetypes.EdgeMemberOf, SourceFile: "pkg/db.go", Line: 10})

	// Type that does NOT satisfy (missing Save).
	g.AddNode(&basetypes.Node{
		ID: "pkg/db.go::ReadOnly", Kind: basetypes.KindType, Name: "ReadOnly",
		FilePath: "pkg/db.go", Language: "go", StartLine: 20,
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/db.go::ReadOnly.FindByID", Kind: basetypes.KindMethod, Name: "FindByID",
		FilePath: "pkg/db.go", Language: "go", StartLine: 22,
	})
	g.AddEdge(&basetypes.Edge{From: "pkg/db.go::ReadOnly.FindByID", To: "pkg/db.go::ReadOnly", Kind: basetypes.EdgeMemberOf, SourceFile: "pkg/db.go", Line: 22})

	r := New(g)
	added := r.InferImplements()

	assert.Equal(t, 1, added)

	// Verify the implements edge was added.
	edges := g.GetInEdges("pkg/store.go::Repository")
	var implEdges []*basetypes.Edge
	for _, e := range edges {
		if e.Kind == basetypes.EdgeImplements {
			implEdges = append(implEdges, e)
		}
	}
	assert.Len(t, implEdges, 1)
	assert.Equal(t, "pkg/db.go::SQLRepo", implEdges[0].From)
}

func TestInferImplements_EmptyInterface(t *testing.T) {
	g := graph_memory.New()

	// Empty interface should not match anything.
	g.AddNode(&basetypes.Node{
		ID: "pkg/any.go::Any", Kind: basetypes.KindInterface, Name: "Any",
		FilePath: "pkg/any.go", Language: "go", StartLine: 1,
		Meta: map[string]any{"methods": []string{}},
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/db.go::Foo", Kind: basetypes.KindType, Name: "Foo",
		FilePath: "pkg/db.go", Language: "go", StartLine: 1,
	})

	r := New(g)
	added := r.InferImplements()
	assert.Equal(t, 0, added)
}

func TestResolveAll_PackageQualifiedFunctionCall(t *testing.T) {
	g := graph_memory.New()
	// Caller in languages package calls parser.ParseFile — dispatched as "*.ParseFile"
	g.AddNode(&basetypes.Node{ID: "internal/parser/languages/golang.go::GoExtractor.Extract", Kind: basetypes.KindMethod, Name: "Extract", FilePath: "internal/parser/languages/golang.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "internal/parser/treesitter.go::ParseFile", Kind: basetypes.KindFunction, Name: "ParseFile", FilePath: "internal/parser/treesitter.go", Language: "go"})

	// This is how the Go extractor encodes pkg.Func() calls: "UNRS::*.ParseFile"
	callEdge := &basetypes.Edge{From: "internal/parser/languages/golang.go::GoExtractor.Extract", To: "UNRS::*.ParseFile", Kind: basetypes.EdgeCalls, SourceFile: "internal/parser/languages/golang.go", Line: 94}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "internal/parser/treesitter.go::ParseFile", callEdge.To)
}

func TestResolveMethodCall_TypeAware(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/a.go", Language: "go"})

	// Two methods named "Start" on different types.
	g.AddNode(&basetypes.Node{
		ID: "pkg/server.go::Server.Start", Kind: basetypes.KindMethod, Name: "Start",
		FilePath: "pkg/server.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "Server"},
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/client.go::Client.Start", Kind: basetypes.KindMethod, Name: "Start",
		FilePath: "pkg/client.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "Client"},
	})

	// Call edge with type hint → should resolve to Server.Start.
	callEdge := &basetypes.Edge{
		From: "pkg/a.go::Caller", To: "UNRS::*.Start",
		Kind: basetypes.EdgeCalls, SourceFile: "pkg/a.go", Line: 10,
		Meta: map[string]any{"receiver_type": "Server"},
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/server.go::Server.Start", callEdge.To)
	assert.Equal(t, 0.95, callEdge.Confidence) // same directory + exact type
}

func TestResolveMethodCall_TypeAware_Fallback(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/a.go", Language: "go"})
	g.AddNode(&basetypes.Node{
		ID: "pkg/b.go::Server.Start", Kind: basetypes.KindMethod, Name: "Start",
		FilePath: "pkg/b.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "Server"},
	})

	// Call edge with unknown type → falls back to name-only.
	callEdge := &basetypes.Edge{
		From: "pkg/a.go::Caller", To: "UNRS::*.Start",
		Kind: basetypes.EdgeCalls, SourceFile: "pkg/a.go", Line: 10,
		Meta: map[string]any{"receiver_type": "UnknownType"},
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/b.go::Server.Start", callEdge.To) // falls back to any method match
}

func TestResolveMethodCall_NoMeta(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/a.go", Language: "go"})
	g.AddNode(&basetypes.Node{
		ID: "pkg/b.go::Server.Start", Kind: basetypes.KindMethod, Name: "Start",
		FilePath: "pkg/b.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "Server"},
	})

	// Call edge with nil Meta → existing behavior.
	callEdge := &basetypes.Edge{
		From: "pkg/a.go::Caller", To: "UNRS::*.Start",
		Kind: basetypes.EdgeCalls, SourceFile: "pkg/a.go", Line: 10,
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/b.go::Server.Start", callEdge.To)
}

// Regression: a method passed as a *value* (e.g. `mux.HandleFunc("/p", h.foo)`)
// is captured by the Go extractor as `UNRS::*.foo` with kind=EdgeReads.
// Before the fix the resolver would re-target the edge to the method but
// leave the kind as EdgeReads, hiding it from both get_callers and
// find_usages. The fix promotes the kind to EdgeReferences when the
// field-then-method fallback lands on a method — so HTTP handlers,
// command tables, callback maps all become visible.
func TestResolveAll_MethodValuePromotesReadToReferences(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "pkg/routes.go::RegisterRoutes", Kind: basetypes.KindFunction, Name: "RegisterRoutes",
		FilePath: "pkg/routes.go", Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/handler.go::Handler.HandleHealth", Kind: basetypes.KindMethod, Name: "HandleHealth",
		FilePath: "pkg/handler.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "Handler"},
	})

	// Mirror what the Go extractor emits for `h.HandleHealth` in arg position.
	edge := &basetypes.Edge{
		From: "pkg/routes.go::RegisterRoutes", To: "UNRS::*.HandleHealth",
		Kind: basetypes.EdgeReads, SourceFile: "pkg/routes.go", Line: 42,
		Meta: map[string]any{"receiver_type": "Handler"},
	}
	g.AddEdge(edge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved, "method-value reference should resolve")
	assert.Equal(t, "pkg/handler.go::Handler.HandleHealth", edge.To,
		"edge should point at the real method")
	assert.Equal(t, basetypes.EdgeReferences, edge.Kind,
		"kind should be promoted Reads→References so get_callers/find_usages surface it")
}

// Regression: a return-type or param-type reference must resolve to
// a TYPE, never to a same-named function or method. Before the fix
// the resolver's default case routed `EdgeReturns` / `EdgeTypedAs`
// through resolveFunctionCall, so `func GetLanguage() *tsitter.Language`
// landed on a method named `Language` somewhere unrelated in the
// repo — leaving the `Language` type alias visibly unused and
// triggering false-positive dead-code skulls on every cross-package
// type re-export pattern.
func TestResolveAll_ReturnsAndTypedAsResolveToType(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "pkg/tsitter/tsitter.go::Language", Kind: basetypes.KindType, Name: "Language",
		FilePath: "pkg/tsitter/tsitter.go", StartLine: 30, Language: "go",
	})
	// Decoy method with the same name — pre-fix the resolver picked
	// this because it tried resolveFunctionCall first.
	g.AddNode(&basetypes.Node{
		ID: "pkg/apex/apex.go::Apex.Language", Kind: basetypes.KindMethod, Name: "Language",
		FilePath: "pkg/apex/apex.go", StartLine: 11, Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "Apex"},
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/ocaml/ocaml.go::GetLanguage", Kind: basetypes.KindFunction, Name: "GetLanguage",
		FilePath: "pkg/ocaml/ocaml.go", StartLine: 10, Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/ocaml/ocaml.go::Run#param:lang", Kind: basetypes.KindParam, Name: "lang",
		FilePath: "pkg/ocaml/ocaml.go", StartLine: 20, Language: "go",
	})

	// `func GetLanguage() *tsitter.Language` → EdgeReturns
	retEdge := &basetypes.Edge{
		From: "pkg/ocaml/ocaml.go::GetLanguage", To: "UNRS::Language",
		Kind: basetypes.EdgeReturns, SourceFile: "pkg/ocaml/ocaml.go", Line: 10,
	}
	g.AddEdge(retEdge)

	// `func Run(lang *tsitter.Language)` → EdgeTypedAs on the param
	typedAsEdge := &basetypes.Edge{
		From: "pkg/ocaml/ocaml.go::Run#param:lang", To: "UNRS::Language",
		Kind: basetypes.EdgeTypedAs, SourceFile: "pkg/ocaml/ocaml.go", Line: 20,
	}
	g.AddEdge(typedAsEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 2, stats.Resolved)
	assert.Equal(t, "pkg/tsitter/tsitter.go::Language", retEdge.To,
		"EdgeReturns must resolve to the type, not the same-named method")
	assert.Equal(t, "pkg/tsitter/tsitter.go::Language", typedAsEdge.To,
		"EdgeTypedAs must resolve to the type, not the same-named method")
}

// Regression: a *bare* function name passed as a value (e.g.
// `&cobra.Command{RunE: runClean}`) is extracted as EdgeReads with
// To=`UNRS::runClean`. The heuristic default case calls
// resolveFunctionCall which lands on the function — but until the
// promotion was added the kind stayed as EdgeReads, hiding the
// wire-up site from get_callers / find_usages. Every cobra subcommand
// (and every other "function pointer as struct field" pattern)
// looked like dead code.
func TestResolveAll_BareFunctionValuePromotesReadToReferences(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "cmd/x/main.go::registerClean", Kind: basetypes.KindFunction, Name: "registerClean",
		FilePath: "cmd/x/main.go", Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "cmd/x/clean.go::runClean", Kind: basetypes.KindFunction, Name: "runClean",
		FilePath: "cmd/x/clean.go", Language: "go",
	})

	edge := &basetypes.Edge{
		From: "cmd/x/main.go::registerClean", To: "UNRS::runClean",
		Kind: basetypes.EdgeReads, SourceFile: "cmd/x/main.go", Line: 7,
	}
	g.AddEdge(edge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved, "bare function-value reference should resolve")
	assert.Equal(t, "cmd/x/clean.go::runClean", edge.To, "edge should point at the function")
	assert.Equal(t, basetypes.EdgeReferences, edge.Kind,
		"kind should be promoted Reads→References so get_callers/find_usages surface the wire-up site")
}

// Regression guard: a *real* field read should stay as EdgeReads even after
// the method-value promotion path was added. We add a struct field named
// `count` and a same-named method on a different type, and make sure the
// field-typed receiver picks the field (not the method) and keeps EdgeReads.
func TestResolveAll_FieldReadStaysAsReads(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "pkg/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller",
		FilePath: "pkg/a.go", Language: "go",
	})
	// The actual field we want resolution to pick.
	g.AddNode(&basetypes.Node{
		ID: "pkg/types.go::Counter.count", Kind: basetypes.KindField, Name: "count",
		FilePath: "pkg/types.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "Counter"},
	})

	edge := &basetypes.Edge{
		From: "pkg/a.go::Caller", To: "UNRS::*.count",
		Kind: basetypes.EdgeReads, SourceFile: "pkg/a.go", Line: 7,
		Meta: map[string]any{"receiver_type": "Counter"},
	}
	g.AddEdge(edge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/types.go::Counter.count", edge.To)
	assert.Equal(t, basetypes.EdgeReads, edge.Kind,
		"field-typed resolution must NOT be promoted — only method-typed fallback should be")
}

func TestResolveFile(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "a.go", Kind: basetypes.KindFile, Name: "a.go", FilePath: "a.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "a.go::Foo", Kind: basetypes.KindFunction, Name: "Foo", FilePath: "a.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "b.go::Bar", Kind: basetypes.KindFunction, Name: "Bar", FilePath: "b.go", Language: "go"})

	callEdge := &basetypes.Edge{From: "a.go::Foo", To: "UNRS::Bar", Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 5}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveFile("a.go")

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "b.go::Bar", callEdge.To)
}

// TestResolveMethodCall_ImportReachabilityFilter exercises Pass 0:
// when two methods named "Register" exist in different packages and
// only one of those packages is imported by the caller's file, the
// resolver must pick the imported package's method — not the
// alphabetically-first one across the whole graph (which was the
// original RegisterAll → OverlayManager.Register bug).
func TestResolveMethodCall_ImportReachabilityFilter(t *testing.T) {
	g := graph_memory.New()

	// Caller file in pkg/parser/languages/. Imports pkg/parser only.
	g.AddNode(&basetypes.Node{ID: "pkg/parser/languages/register.go", Kind: basetypes.KindFile, Name: "register.go", FilePath: "pkg/parser/languages/register.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "pkg/parser/languages/register.go::RegisterAll", Kind: basetypes.KindFunction, Name: "RegisterAll", FilePath: "pkg/parser/languages/register.go", Language: "go"})

	// Imported package: pkg/parser
	g.AddNode(&basetypes.Node{ID: "pkg/parser/registry.go", Kind: basetypes.KindFile, Name: "registry.go", FilePath: "pkg/parser/registry.go", Language: "go"})
	g.AddNode(&basetypes.Node{
		ID: "pkg/parser/registry.go::Registry.Register", Kind: basetypes.KindMethod, Name: "Register",
		FilePath: "pkg/parser/registry.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "Registry"},
	})

	// Unrelated package: pkg/daemon. NOT imported.
	g.AddNode(&basetypes.Node{ID: "pkg/daemon/overlay.go", Kind: basetypes.KindFile, Name: "overlay.go", FilePath: "pkg/daemon/overlay.go", Language: "go"})
	g.AddNode(&basetypes.Node{
		ID: "pkg/daemon/overlay.go::OverlayManager.Register", Kind: basetypes.KindMethod, Name: "Register",
		FilePath: "pkg/daemon/overlay.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "OverlayManager"},
	})

	// Import edge: register.go → pkg/parser/registry.go (pre-resolved).
	g.AddEdge(&basetypes.Edge{
		From:       "pkg/parser/languages/register.go",
		To:         "pkg/parser/registry.go",
		Kind:       basetypes.EdgeImports,
		SourceFile: "pkg/parser/languages/register.go", Line: 3,
	})

	// Unresolved method call without receiver_type — exercises the
	// fallback path. With Pass 0 in place, only Registry.Register
	// survives the reachability filter.
	callEdge := &basetypes.Edge{
		From:       "pkg/parser/languages/register.go::RegisterAll",
		To:         "UNRS::*.Register",
		Kind:       basetypes.EdgeCalls,
		SourceFile: "pkg/parser/languages/register.go",
		Line:       7,
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/parser/registry.go::Registry.Register", callEdge.To,
		"reachability filter should pick the imported package's method")
}

// TestResolveMethodCall_LocalityPrefersSamePackage covers the locality
// fallback: when two methods named "Do" survive Pass 0 (both packages
// imported), the same-package method beats any cross-package candidate
// regardless of name order.
func TestResolveMethodCall_LocalityPrefersSamePackage(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "pkg/a/main.go", Kind: basetypes.KindFile, FilePath: "pkg/a/main.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "pkg/a/main.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/a/main.go", Language: "go"})

	// Same-package candidate: pkg/a/helpers.go::Helper.Do
	g.AddNode(&basetypes.Node{ID: "pkg/a/helpers.go", Kind: basetypes.KindFile, FilePath: "pkg/a/helpers.go", Language: "go"})
	g.AddNode(&basetypes.Node{
		ID: "pkg/a/helpers.go::Helper.Do", Kind: basetypes.KindMethod, Name: "Do",
		FilePath: "pkg/a/helpers.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "Helper"},
	})

	// Imported but cross-package: pkg/aaa/util.go::AAA.Do (sorts first
	// alphabetically — the old fallback would pick this).
	g.AddNode(&basetypes.Node{ID: "pkg/aaa/util.go", Kind: basetypes.KindFile, FilePath: "pkg/aaa/util.go", Language: "go"})
	g.AddNode(&basetypes.Node{
		ID: "pkg/aaa/util.go::AAA.Do", Kind: basetypes.KindMethod, Name: "Do",
		FilePath: "pkg/aaa/util.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "AAA"},
	})

	// Caller's file imports pkg/aaa, so both packages are reachable.
	g.AddEdge(&basetypes.Edge{
		From:       "pkg/a/main.go",
		To:         "pkg/aaa/util.go",
		Kind:       basetypes.EdgeImports,
		SourceFile: "pkg/a/main.go", Line: 3,
	})

	callEdge := &basetypes.Edge{
		From:       "pkg/a/main.go::Caller",
		To:         "UNRS::*.Do",
		Kind:       basetypes.EdgeCalls,
		SourceFile: "pkg/a/main.go",
		Line:       10,
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	assert.Equal(t, "pkg/a/helpers.go::Helper.Do", callEdge.To,
		"same-package candidate should win the locality fallback")
}

// TestResolveMethodCall_InterfaceDispatchFanOut verifies that when the
// receiver type names a graph interface AND multiple reachable methods
// of that name exist, the edge is annotated as interface dispatch.
func TestResolveMethodCall_InterfaceDispatchFanOut(t *testing.T) {
	g := graph_memory.New()

	g.AddNode(&basetypes.Node{ID: "pkg/main.go", Kind: basetypes.KindFile, FilePath: "pkg/main.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "pkg/main.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", Language: "go"})

	// Interface "Notifier" with method "Notify".
	g.AddNode(&basetypes.Node{
		ID: "pkg/notifier.go::Notifier", Kind: basetypes.KindInterface, Name: "Notifier",
		FilePath: "pkg/notifier.go", Language: "go",
	})

	// Two implementations of Notify in the same package as the caller.
	g.AddNode(&basetypes.Node{
		ID: "pkg/email.go::EmailNotifier.Notify", Kind: basetypes.KindMethod, Name: "Notify",
		FilePath: "pkg/email.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "EmailNotifier"},
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/sms.go::SMSNotifier.Notify", Kind: basetypes.KindMethod, Name: "Notify",
		FilePath: "pkg/sms.go", Language: "go",
		Meta: map[string]any{basetypes.MetaReceiver: "SMSNotifier"},
	})

	// Receiver type is the interface itself — ambiguous dispatch.
	callEdge := &basetypes.Edge{
		From:       "pkg/main.go::Caller",
		To:         "UNRS::*.Notify",
		Kind:       basetypes.EdgeCalls,
		SourceFile: "pkg/main.go",
		Line:       10,
		Meta:       map[string]any{"receiver_type": "Notifier"},
	}
	g.AddEdge(callEdge)

	r := New(g)
	stats := r.ResolveAll()

	assert.Equal(t, 1, stats.Resolved)
	require.NotNil(t, callEdge.Meta)
	assert.Equal(t, "interface", callEdge.Meta["dispatch"],
		"edge should be marked as interface dispatch when receiver is an interface and multiple impls exist")
	assert.Equal(t, basetypes.OriginLSPDispatch, callEdge.Origin)
}
