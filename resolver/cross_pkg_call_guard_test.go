package resolver

import (
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/javascript"
	"github.com/winezer0/parser/languages/typescript"
)

// buildGraphFromSources extracts every fixture file with the extractor
// matching its suffix (.ts/.tsx 鈫?TypeScript, otherwise JavaScript) and
// loads the resulting nodes and edges into a fresh graph. It is the
// faithful end-to-end harness for the resolver tests below: a real
// extractor produces the unresolved edges, then ResolveAll runs against
// them exactly as it does on a live index.
func buildGraphFromSources(t *testing.T, files map[string]string) graph_store.Store {
	t.Helper()
	g := graph_memory.New()
	ts := typescript.NewTypeScriptExtractor()
	js := javascript.NewJavaScriptExtractor()
	for path, src := range files {
		if strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".tsx") {
			r, err := ts.Extract(path, []byte(src))
			if err != nil {
				t.Fatalf("ts extract %s: %v", path, err)
			}
			for _, n := range r.Nodes {
				g.AddNode(n)
			}
			for _, e := range r.Edges {
				g.AddEdge(e)
			}
			continue
		}
		r, err := js.Extract(path, []byte(src))
		if err != nil {
			t.Fatalf("js extract %s: %v", path, err)
		}
		for _, n := range r.Nodes {
			g.AddNode(n)
		}
		for _, e := range r.Edges {
			g.AddEdge(e)
		}
	}
	return g
}

// callEdgeTo returns the resolved To-end of the call/reference edge that
// leaves fromID at the given 1-based line. Empty string when no such
// edge exists.
func callEdgeTo(g graph_store.Store, fromID string, line int) string {
	for _, e := range g.GetOutEdges(fromID) {
		if (e.Kind == basetypes.EdgeCalls || e.Kind == basetypes.EdgeReferences) && e.Line == line {
			return e.To
		}
	}
	return ""
}

// TestJSTSCallEdges_FalsePositivesAndNegatives drives the three mis-
// resolution patterns through a real extract 鈫?resolve pipeline. Each
// row asserts both halves of the contract: the genuine edge that must
// still resolve, and the false-positive edge that must be suppressed.
func findNodeID(g graph_store.Store, fileName, name string, kind basetypes.NodeKind) string {
	for n := range g.NodesByKind(kind) {
		if n == nil || n.Name != name {
			continue
		}
		if strings.HasPrefix(n.FilePath, fileName) {
			return n.ID
		}
	}
	return ""
}

func nodeIDByRef(g graph_store.Store, fileName, name string, kind basetypes.NodeKind, receiver string) string {
	for n := range g.NodesByKind(kind) {
		if n == nil || n.Name != name {
			continue
		}
		if !strings.HasPrefix(n.FilePath, fileName) {
			continue
		}
		if receiver == "" {
			return n.ID
		}
		if n.TypeName == receiver {
			return n.ID
		}
	}
	return ""
}

func TestJSTSCallEdges_FalsePositivesAndNegatives(t *testing.T) {
	cases := []struct {
		name         string
		files        map[string]string
		callFileName string
		callFuncName string
		callLine     int
		// wantRef: "fileName|funcName" — node the call MUST resolve to
		wantRef string
		// forbidRef: "fileName|funcName" — node the call must NOT resolve to
		forbidRef string
		// wantUnresolved requires the edge to stay an `UNRS::` placeholder
		wantUnresolved bool
	}{
		{
			name: "object-literal shorthand resolves to member",
			files: map[string]string{
				"svc/api.ts": `function doWork(): number { return 1; }
export const api = {
  process(): number { return doWork(); },
};
function caller(): void {
  api.process();
}
`,
			},
			callFileName: "svc/api.ts",
			callFuncName: "caller",
			callLine:     6,
			wantRef:      "svc/api.ts|process",
		},
		{
			name: "object-literal shorthand does not bind to free function",
			files: map[string]string{
				"svc/api.ts": `export const api = {
  process(): number { return 1; },
};
function caller(): void {
  api.process();
}
`,
				"other/free.ts": `export function process(): number { return 99; }`,
			},
			callFileName: "svc/api.ts",
			callFuncName: "caller",
			callLine:     5,
			wantRef:      "svc/api.ts|process",
			forbidRef:    "other/free.ts|process",
		},
		{
			name: "factory dispatch resolves same-package handler",
			files: map[string]string{
				"app/run.ts": `function run(): void {
  const h = makeHandler('a');
  h.handle();
}
`,
				"app/handlers.ts": `export class AlphaHandler {
  handle(): number { return 1; }
}
`,
			},
			callFileName: "app/run.ts",
			callFuncName: "run",
			callLine:     3,
			wantRef:      "app/handlers.ts|handle",
		},
		{
			name: "factory dispatch does not bind across un-imported package",
			files: map[string]string{
				"app/run.ts": `function run(): void {
  const h = makeHandler('a');
  h.handle();
}
`,
				"vendor/other.ts": `export class OtherHandler {
  handle(): number { return 1; }
}
`,
			},
			callFileName:   "app/run.ts",
			callFuncName:   "run",
			callLine:       3,
			forbidRef:       "vendor/other.ts|handle",
			wantUnresolved: true,
		},
		{
			name: "namespace member call does not bind to free function",
			files: map[string]string{
				"app/main.ts": `function run(): void {
  const ns = { other: 1 };
  ns.lookup('x');
}
`,
				"lib/lookup.ts": `export function lookup(s: string): string { return s; }`,
			},
			callFileName:   "app/main.ts",
			callFuncName:   "run",
			callLine:       3,
			forbidRef:       "lib/lookup.ts|lookup",
			wantUnresolved: true,
		},
		{
			name: "imported namespace member call resolves",
			files: map[string]string{
				"app/main.ts": `import * as helpers from './helpers';
function run(): void {
  helpers.lookup('x');
}
`,
				"app/helpers/index.ts": `export function lookup(s: string): string { return s; }`,
			},
			callFileName: "app/main.ts",
			callFuncName: "run",
			callLine:     3,
			wantRef:      "app/helpers/index.ts|lookup",
		},
		{
			name: "javascript object-literal shorthand resolves to member",
			files: map[string]string{
				"svc/api.js": `export const api = {
  process() { return 1; },
};
function caller() {
  api.process();
}
`,
				"other/free.js": `export function process() { return 99; }`,
			},
			callFileName: "svc/api.js",
			callFuncName: "caller",
			callLine:     5,
			wantRef:      "svc/api.js|process",
			forbidRef:    "other/free.js|process",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := buildGraphFromSources(t, tc.files)
			New(g).ResolveAll()

			// Look up actual caller ID dynamically
			callerID := findNodeID(g, tc.callFileName, tc.callFuncName, basetypes.KindFunction)
			if callerID == "" {
				t.Fatalf("caller node not found: %s.%s", tc.callFileName, tc.callFuncName)
			}

			got := callEdgeTo(g, callerID, tc.callLine)
			if got == "" {
				t.Fatalf("no call edge found from %s.%s at line %d", tc.callFileName, tc.callFuncName, tc.callLine)
			}

			// Resolve wantRef/forbidRef to actual IDs
			var wantTo, forbidTo string
			if tc.wantRef != "" {
				wantTo = nodeIDByRef(g, strings.SplitN(tc.wantRef, "|", 2)[0], strings.SplitN(tc.wantRef, "|", 2)[1], basetypes.KindFunction, "")
			}
			if tc.forbidRef != "" {
				forbidTo = nodeIDByRef(g, strings.SplitN(tc.forbidRef, "|", 2)[0], strings.SplitN(tc.forbidRef, "|", 2)[1], basetypes.KindFunction, "")
			}

			if wantTo != "" && got != wantTo {
				t.Errorf("call resolved to %q, want %q", got, wantTo)
			}
			if forbidTo != "" && got == forbidTo {
				t.Errorf("call mis-resolved to forbidden cross-package target %q", got)
			}
			if tc.wantUnresolved && !repoutils.IsUnresolvedTarget(got) {
				t.Errorf("call resolved to %q, expected it to stay unresolved (false positive should be suppressed)", got)
			}
		})
	}
}
// TestCrossPackageGuard_RevertsUnreachableNameMatch exercises the guard
// directly on a hand-built graph: a function call whose only same-name
// candidate lives in a package the caller never imports must be
// reverted to its unresolved placeholder, while the same call resolves
// and stays when the candidate's package is imported or same-package.
func TestCrossPackageGuard_RevertsUnreachableNameMatch(t *testing.T) {
	cases := []struct {
		name string
		// importedDir, when non-empty, adds an EdgeImports from the
		// caller file to that directory.
		importedDir string
		// targetDir is the directory the only `helper` candidate lives in.
		targetDir string
		// wantResolved is the expected resolved To (empty 鈫?must stay
		// unresolved).
		wantResolved string
	}{
		{
			name:         "same-package candidate is kept",
			targetDir:    "pkgA",
			wantResolved: "pkgA/b.go::helper",
		},
		{
			name:         "imported-package candidate is kept",
			importedDir:  "pkgB",
			targetDir:    "pkgB",
			wantResolved: "pkgB/b.go::helper",
		},
		{
			name:         "un-imported-package candidate is reverted",
			importedDir:  "pkgB",
			targetDir:    "pkgC",
			wantResolved: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := graph_memory.New()
			g.AddNode(&basetypes.Node{ID: "pkgA/a.go", Kind: basetypes.KindFile, FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
			g.AddNode(&basetypes.Node{ID: "pkgA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})

			// The only `helper` candidate lives in targetDir.
			targetFile := tc.targetDir + "/b.go"
			targetID := targetFile + "::helper"
			g.AddNode(&basetypes.Node{ID: targetFile, Kind: basetypes.KindFile, FilePath: targetFile, Language: "go", PkgName: "r"})
			g.AddNode(&basetypes.Node{ID: targetID, Kind: basetypes.KindFunction, Name: "helper", FilePath: targetFile, Language: "go", PkgName: "r"})

			// A decoy file in the imported package so the import resolves
			// to a real directory even when the candidate lives elsewhere.
			if tc.importedDir != "" && tc.importedDir != tc.targetDir {
				decoy := tc.importedDir + "/x.go"
				g.AddNode(&basetypes.Node{ID: decoy, Kind: basetypes.KindFile, FilePath: decoy, Language: "go", PkgName: "r"})
			}
			if tc.importedDir != "" {
				g.AddEdge(&basetypes.Edge{
					From: "pkgA/a.go", To: "UNRS::import::" + tc.importedDir,
					Kind: basetypes.EdgeImports, SourceFile: "pkgA/a.go", Line: 1,
				})
			}

			call := &basetypes.Edge{
				From: "pkgA/a.go::Caller", To: "UNRS::helper",
				Kind: basetypes.EdgeCalls, SourceFile: "pkgA/a.go", Line: 5,
			}
			g.AddEdge(call)

			New(g).ResolveAll()

			// Whatever the resolver and guard did, the edge's identity
			// stays internally consistent 鈥?the guard routes its Origin
			// revert through SetEdgeProvenance, so the out- and in-edge
			// views never disagree on provenance.
			if err := g.VerifyEdgeIdentities(); err != nil {
				t.Fatalf("edge identities inconsistent after resolve: %v", err)
			}

			if tc.wantResolved == "" {
				if call.To != "UNRS::helper" {
					t.Errorf("guard should have reverted the edge; To = %q, want UNRS::helper", call.To)
				}
				// A reverted edge must carry no resolution provenance.
				if call.Origin != "" {
					t.Errorf("reverted edge kept Origin %q, want empty", call.Origin)
				}
				return
			}
			if call.To != tc.wantResolved {
				t.Errorf("call resolved to %q, want %q", call.To, tc.wantResolved)
			}
		})
	}
}

// TestCrossPackageGuard_RevertRoutedThroughProvenance proves the guard's
// provenance revert goes through Graph.SetEdgeProvenance rather than a
// bare Origin write: when the edge being reverted carries a resolution
// Origin, clearing it is counted as an edge-identity revision, and the
// resulting graph stays identity-consistent across both adjacency views.
//
// The guard internally resets To and Origin together; this test stamps
// a weak Origin on the same logical edge through the sanctioned path,
// then re-derives the guard's exact revert sequence (SetEdgeProvenance
// to drop the Origin, then the target revert + re-bucket) to assert
// that path records the churn.
func TestCrossPackageGuard_RevertRoutedThroughProvenance(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgC/b.go::helper", Kind: basetypes.KindFunction, Name: "helper", FilePath: "pkgC/b.go", Language: "go", PkgName: "r"})

	// A call edge as it sits post-resolution: pointed at a (to be
	// rejected) cross-package target with a weak resolution Origin.
	call := &basetypes.Edge{
		From: "pkgA/a.go::Caller", To: "pkgC/b.go::helper",
		Kind: basetypes.EdgeCalls, SourceFile: "pkgA/a.go", Line: 5,
		Origin: basetypes.OriginTextMatched,
	}
	g.AddEdge(call)
	baseline := g.EdgeIdentityRevisions()

	// The guard's revert: drop provenance via SetEdgeProvenance, then
	// revert the target and re-bucket 鈥?mirrors cross_pkg_guard.go.
	oldResolved := call.To
	if !g.SetEdgeProvenance(call, "") {
		t.Fatal("clearing a non-empty resolution Origin must change identity")
	}
	call.To = "UNRS::helper"
	call.Confidence = 0
	g.ReindexEdge(call, oldResolved)

	if g.EdgeIdentityRevisions() != baseline+1 {
		t.Errorf("guard revert must record exactly one identity revision: got %d, want %d",
			g.EdgeIdentityRevisions(), baseline+1)
	}
	if err := g.VerifyEdgeIdentities(); err != nil {
		t.Fatalf("edge identities inconsistent after guarded revert: %v", err)
	}
	if got := g.GetOutEdges("pkgA/a.go::Caller"); len(got) != 1 || got[0].To != "UNRS::helper" || got[0].Origin != "" {
		t.Errorf("reverted edge has wrong state: %+v", got)
	}
}

// TestCrossPackageGuard_KeepsImportedMethodCall verifies the guard does
// not strip a genuine cross-package method call: a `*.handle` member
// call resolving to a method whose package the caller imports survives.
func TestCrossPackageGuard_KeepsImportedMethodCall(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go", Kind: basetypes.KindFile, FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgA/a.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkgA/a.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgB/b.go", Kind: basetypes.KindFile, FilePath: "pkgB/b.go", Language: "go", PkgName: "r"})
	g.AddNode(&basetypes.Node{ID: "pkgB/b.go::Worker.handle", Kind: basetypes.KindMethod, Name: "handle", FilePath: "pkgB/b.go", Language: "go", PkgName: "r"})

	g.AddEdge(&basetypes.Edge{From: "pkgA/a.go", To: "UNRS::import::pkgB", Kind: basetypes.EdgeImports, SourceFile: "pkgA/a.go", Line: 1})
	call := &basetypes.Edge{From: "pkgA/a.go::Caller", To: "UNRS::*.handle", Kind: basetypes.EdgeCalls, SourceFile: "pkgA/a.go", Line: 5}
	g.AddEdge(call)

	New(g).ResolveAll()

	if call.To != "pkgB/b.go::Worker.handle" {
		t.Errorf("imported-package method call was dropped; To = %q, want pkgB/b.go::Worker.handle", call.To)
	}
}

// TestCrossPackageGuard_LeavesExternEdges confirms the guard never
// touches `extern::`-shaped resolutions: those carry an explicit import
// path as evidence and are not name-only guesses, so a cross-package
// extern call to an indexed symbol must stay resolved.
func TestCrossPackageGuard_LeavesExternEdges(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "consumer/main.go", Kind: basetypes.KindFile, FilePath: "consumer/main.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "consumer/main.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "consumer/main.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "lib/pkg/pkg.go", Kind: basetypes.KindFile, FilePath: "lib/pkg/pkg.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "lib/pkg/pkg.go::DoThing", Kind: basetypes.KindFunction, Name: "DoThing", FilePath: "lib/pkg/pkg.go", Language: "go"})

	call := &basetypes.Edge{
		From: "consumer/main.go::Caller", To: "UNRS::extern::lib/pkg::DoThing",
		Kind: basetypes.EdgeCalls, SourceFile: "consumer/main.go", Line: 5,
	}
	g.AddEdge(call)

	New(g).ResolveAll()

	if call.To != "lib/pkg/pkg.go::DoThing" {
		t.Errorf("extern-qualified call was wrongly reverted by the guard; To = %q", call.To)
	}
}
