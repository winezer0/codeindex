package plugins

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/rust"
)

// buildRustGraph extracts each file via the real Rust extractor and
// loads the result into a fresh in-memory graph.
func buildRustGraph(t *testing.T, files map[string]string) graph_store.Store {
	t.Helper()
	g := graph_memory.New()
	e := rust.NewRustExtractor()
	for path, src := range files {
		r, err := e.Extract(path, []byte(src))
		require.NoError(t, err, "rust extract %s", path)
		for _, n := range r.Nodes {
			g.AddNode(n)
		}
		for _, ed := range r.Edges {
			g.AddEdge(ed)
		}
	}
	return g
}

// findMethod returns the ID of a Rust method node matching (fileName, name, receiver).
func findMethod(t *testing.T, g graph_store.Store, fileName, name, receiver string) string {
	t.Helper()
	for n := range g.NodesByKind(basetypes.KindMethod) {
		if n.Language != "rust" || n.Name != name || !strings.HasPrefix(n.FilePath, fileName) {
			continue
		}
		if n.Meta != nil {
			if r, _ := n.Meta[basetypes.MetaReceiver].(string); r == receiver {
				return n.ID
			}
		}
	}
	t.Fatalf("method %s.%s not found in graph", receiver, name)
	return ""
}

// findFunc returns the ID of a Rust free function node matching (fileName, name).
func findFunc(t *testing.T, g graph_store.Store, fileName, name string) string {
	t.Helper()
	for n := range g.NodesByKind(basetypes.KindFunction) {
		if n.Language != "rust" || n.Name != name || !strings.HasPrefix(n.FilePath, fileName) {
			continue
		}
		return n.ID
	}
	t.Fatalf("function %s not found in graph", name)
	return ""
}

// callTargetsFromRust collects the To-end of every call edge leaving fromID.
func callTargetsFromRust(g graph_store.Store, fromID string) []string {
	var out []string
	for _, e := range g.GetOutEdges(fromID) {
		if e.Kind == basetypes.EdgeCalls {
			out = append(out, e.To)
		}
	}
	return out
}

// ── Tests ────────────────────────────────────────────────────────────

// TestRustScope_ImplMethodOwner: Foo::new() in run() resolves to
// impl Foo's new method, not Bar's new.
func TestRustScope_ImplMethodOwner(t *testing.T) {
	src := `
struct Foo {}

impl Foo {
    fn new() -> Foo { Foo {} }
}

struct Bar {}

impl Bar {
    fn new() -> Bar { Bar {} }
}

fn run() {
    let _f = Foo::new();
}
`
	g := buildRustGraph(t, map[string]string{"lib.rs": src})

	// The extractor resolves intra-file path calls at extraction time,
	// so the resolver may land 0 additional edges. That is correct.
	resolveRustScopeCalls(g)

	runID := findFunc(t, g, "lib.rs", "run")
	wantNew := findMethod(t, g, "lib.rs", "new", "Foo")
	wantBar := findMethod(t, g, "lib.rs", "new", "Bar")

	targets := callTargetsFromRust(g, runID)
	require.Contains(t, targets, wantNew, "Foo::new() should resolve to Foo's new, got %v", targets)
	require.NotContains(t, targets, wantBar, "Foo::new() must NOT land on Bar's new")
}

// TestRustScope_SelfReceiver: self.bar() and Self::new() inside
// impl Foo land on Foo.bar / Foo.new respectively.
func TestRustScope_SelfReceiver(t *testing.T) {
	src := `
struct Foo {}

impl Foo {
    fn new() -> Foo { Foo {} }
    fn bar(&self) {}
    fn run(&self) {
        self.bar();
        let _x = Self::new();
    }
}

struct Other {}

impl Other {
    fn bar(&self) {}
    fn new() -> Other { Other {} }
}
`
	g := buildRustGraph(t, map[string]string{"lib.rs": src})

	resolveRustScopeCalls(g)

	runID := findMethod(t, g, "lib.rs", "run", "Foo")
	wantBar := findMethod(t, g, "lib.rs", "bar", "Foo")
	wantNew := findMethod(t, g, "lib.rs", "new", "Foo")
	otherBar := findMethod(t, g, "lib.rs", "bar", "Other")
	otherNew := findMethod(t, g, "lib.rs", "new", "Other")

	targets := callTargetsFromRust(g, runID)
	require.Contains(t, targets, wantBar, "self.bar() should resolve to Foo.bar, got %v", targets)
	require.Contains(t, targets, wantNew, "Self::new() should resolve to Foo.new, got %v", targets)
	require.NotContains(t, targets, otherBar, "self.bar() must not resolve to Other.bar")
	require.NotContains(t, targets, otherNew, "Self::new() must not resolve to Other.new")
}

// TestRustScope_ModulePath: crate::util::helper() resolves to the
// helper free function via its trailing segment.
func TestRustScope_ModulePath(t *testing.T) {
	src := `
fn helper() {}

fn run() {
    crate::util::helper();
    super::helper();
    self::helper();
}
`
	g := buildRustGraph(t, map[string]string{"lib.rs": src})

	resolveRustScopeCalls(g)

	runID := findFunc(t, g, "lib.rs", "run")
	wantHelper := findFunc(t, g, "lib.rs", "helper")
	require.NotNil(t, g.GetNode(wantHelper))

	targets := callTargetsFromRust(g, runID)
	count := 0
	for _, tgt := range targets {
		if tgt == wantHelper {
			count++
		}
	}
	require.GreaterOrEqual(t, count, 1, "crate::util::helper() should resolve to helper, got %v", targets)

	// The module-path bindings should ride at ast_inferred.
	for _, e := range g.GetOutEdges(runID) {
		if e.Kind == basetypes.EdgeCalls && e.To == wantHelper {
			require.Equal(t, basetypes.OriginASTInferred, e.Origin, "module-path binding should be ast_inferred")
		}
	}
}

// TestRustScope_LocalShadowsImport: a local parameter shadows an
// imported item with the same name — the call stays unresolved.
func TestRustScope_LocalShadowsImport(t *testing.T) {
	src := `
fn helper() {}

fn run(helper: u32) {
    self::helper();
}
`
	g := buildRustGraph(t, map[string]string{"lib.rs": src})

	resolveRustScopeCalls(g)

	runID := findFunc(t, g, "lib.rs", "run")
	helperID := findFunc(t, g, "lib.rs", "helper")

	for _, e := range g.GetOutEdges(runID) {
		if e.Kind != basetypes.EdgeCalls {
			continue
		}
		require.NotEqual(t, helperID, e.To,
			"shadowed self::helper() must not resolve to the free function while a local `helper` is in scope")
		require.True(t, repoutils.IsUnresolvedTarget(e.To),
			"shadowed call should remain unresolved, got %s", e.To)
	}
}

// TestRustScope_AmbiguousResolvesToSameFile: two types with the same name
// each have the method — the call resolves to the same-file type.
func TestRustScope_AmbiguousResolvesToSameFile(t *testing.T) {
	fileA := `
struct Widget {}

impl Widget {
    fn build() -> Widget { Widget {} }
}
`
	fileB := `
struct Widget {}

impl Widget {
    fn build() -> Widget { Widget {} }
}

fn run() {
    let _w = Widget::build();
}
`
	g := buildRustGraph(t, map[string]string{"a.rs": fileA, "b.rs": fileB})

	resolveRustScopeCalls(g)

	runID := findFunc(t, g, "b.rs", "run")
	wantBuild := findMethod(t, g, "b.rs", "build", "Widget")
	otherBuild := findMethod(t, g, "a.rs", "build", "Widget")

	foundSame := false
	for _, e := range g.GetOutEdges(runID) {
		if e.Kind != basetypes.EdgeCalls || e.To != wantBuild {
			continue
		}
		foundSame = true
		break
	}
	require.True(t, foundSame,
		"Widget::build() in b.rs must resolve to the same-file Widget, not stay unresolved")

	for _, e := range g.GetOutEdges(runID) {
		if e.Kind != basetypes.EdgeCalls {
			continue
		}
		require.NotEqual(t, otherBuild, e.To,
			"Widget::build() must not resolve to a.rs Widget")
	}
}

// TestRustScope_Idempotent: a second run does not alter the resolved
// state nor produce additional rebindings.
func TestRustScope_Idempotent(t *testing.T) {
	src := `
struct Foo {}

impl Foo {
    fn new() -> Foo { Foo {} }
    fn run(&self) {
        let _f = Foo::new();
        self.helper();
    }
    fn helper(&self) {}
}
`
	g := buildRustGraph(t, map[string]string{"lib.rs": src})

	first := resolveRustScopeCalls(g)

	runID := findMethod(t, g, "lib.rs", "run", "Foo")
	before := callTargetsFromRust(g, runID)

	second := resolveRustScopeCalls(g)
	require.Equal(t, 0, second, "second run should land no NEW edges (already resolved)")

	after := callTargetsFromRust(g, runID)
	require.ElementsMatch(t, before, after, "edge targets must be stable across runs")

	// Verify at least X edges were resolved overall.
	// The extractor already resolves Foo::new(), so first pass might
	// only resolve self.helper(). We check that at least self.helper()
	// resolved.
	require.GreaterOrEqual(t, first, 1, "expected at least self.helper() to be resolved")
}

// TestRustScope_NoOpOnNonRust: the pass is a no-op when there are no
// Rust nodes.
func TestRustScope_NoOpOnNonRust(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "x.go::F", Kind: basetypes.KindFunction, Name: "F", Language: "go"})
	require.Equal(t, 0, resolveRustScopeCalls(g))
}

// TestRustScope_ExtractorStampsPathMeta: the extractor stamps
// rust_path meta on path-style call edges so the resolver can
// consume them.
func TestRustScope_ExtractorStampsPathMeta(t *testing.T) {
	src := `
struct Foo {}
impl Foo { fn new() -> Foo { Foo {} } }
fn run() { let _f = Foo::new(); }
`
	g := buildRustGraph(t, map[string]string{"lib.rs": src})

	runID := findFunc(t, g, "lib.rs", "run")
	e := findCallWithPathMeta(g, runID)
	require.NotNil(t, e, "Foo::new() call edge should carry rust_path meta")
	require.Equal(t, "Foo::new", e.Meta["rust_path"])
}

func findCallWithPathMeta(g graph_store.Store, fromID string) *basetypes.Edge {
	for _, e := range g.GetOutEdges(fromID) {
		if e.Kind != basetypes.EdgeCalls || e.Meta == nil {
			continue
		}
		if _, ok := e.Meta["rust_path"]; ok {
			return e
		}
	}
	return nil
}
