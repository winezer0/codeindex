package passes

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/golang"
	"github.com/winezer0/parser/languages/javascript"
	"github.com/winezer0/parser/languages/python"
	"github.com/winezer0/parser/languages/typescript"
)

// =============================================================================
// Test helpers
// =============================================================================

// buildMultiLangGraph 按文件扩展名选择对应语言的 extractor 提取 fixture 并加载到图中。
func buildMultiLangGraph(t *testing.T, files map[string]string) graph_store.Store {
	t.Helper()
	g := graph_memory.New()
	for path, src := range files {
		var (
			nodes []*basetypes.Node
			edges []*basetypes.Edge
		)
		switch {
		case strings.HasSuffix(path, ".go"):
			r, err := golang.NewGoExtractor().Extract(path, []byte(src))
			require.NoError(t, err, "go extract %s", path)
			nodes, edges = r.Nodes, r.Edges
		case strings.HasSuffix(path, ".py"):
			r, err := python.NewPythonExtractor().Extract(path, []byte(src))
			require.NoError(t, err, "py extract %s", path)
			nodes, edges = r.Nodes, r.Edges
		case strings.HasSuffix(path, ".ts"), strings.HasSuffix(path, ".tsx"):
			r, err := typescript.NewTypeScriptExtractor().Extract(path, []byte(src))
			require.NoError(t, err, "ts extract %s", path)
			nodes, edges = r.Nodes, r.Edges
		default:
			r, err := javascript.NewJavaScriptExtractor().Extract(path, []byte(src))
			require.NoError(t, err, "js extract %s", path)
			nodes, edges = r.Nodes, r.Edges
		}
		for _, n := range nodes {
			g.AddNode(n)
		}
		for _, e := range edges {
			g.AddEdge(e)
		}
	}
	return g
}

// resolveAndSynthesize 运行分辨率流水线后执行合成 pass。
func resolveAndSynthesize(g graph_store.Store, enabled bool) int {
	resolver.New(g).ResolveAll()
	return SynthesizeExternalCalls(g, enabled)
}

// callTargetsFrom 收集 fromID 的所有调用/引用边目标。
func callTargetsFrom(g graph_store.Store, fromID string) []string {
	var out []string
	for _, e := range g.GetOutEdges(fromID) {
		if e.Kind == basetypes.EdgeCalls || e.Kind == basetypes.EdgeReferences {
			out = append(out, e.To)
		}
	}
	return out
}

// firstOutEdgeByKind 返回 fromID 的第一条指定类型的出边。
func firstOutEdgeByKind(g graph_store.Store, fromID string, kind basetypes.EdgeKind) *basetypes.Edge {
	for _, e := range g.GetOutEdges(fromID) {
		if e.Kind == kind {
			return e
		}
	}
	return nil
}

// =============================================================================
// Tests: SynthesizeExternalCalls (from external_calls_test.go)
// =============================================================================

func TestSynthesizeExternalCalls(t *testing.T) {
	cases := []struct {
		name            string
		files           map[string]string
		callerID        string
		wantSyntheticID string
		wantEcosystem   string
		wantImportPath  string
		noiseOnly       bool
	}{
		{
			name: "un-indexed npm package call",
			files: map[string]string{
				"web/api.ts": `import axios from "axios";
export function fetchUser(): void {
  axios.get("/user");
}`,
			},
			callerID:        "NODE::[function]::[fetchUser]::[web/api.ts]::[2]::[7]::[PkgName:web]::[ArgCount:0]",
			wantSyntheticID: externalCallNodeID("dep", "axios"),
			wantEcosystem:   "dep",
			wantImportPath:  "axios",
		},
		{
			name: "sibling-service client SDK call",
			files: map[string]string{
				"web/orders.ts": `import billing from "@acme/billing-service-client";
export function charge(): void {
  billing.createInvoice();
}`,
			},
			callerID:        "NODE::[function]::[charge]::[web/orders.ts]::[2]::[7]::[PkgName:web]::[ArgCount:0]",
			wantSyntheticID: externalCallNodeID("dep", "@acme/billing-service-client"),
			wantEcosystem:   "dep",
			wantImportPath:  "@acme/billing-service-client",
		},
		{
			name: "un-indexed go module call",
			files: map[string]string{
				"svc/main.go": `package main

import "github.com/acme/stripe"

func Pay() {
	stripe.New("key")
}`,
			},
			callerID:        "NODE::[function]::[Pay]::[svc/main.go]::[5]::[0]::[PkgName:main]",
			wantSyntheticID: externalCallNodeID("dep", "github.com/acme/stripe"),
			wantEcosystem:   "dep",
			wantImportPath:  "github.com/acme/stripe",
		},
		{
			name: "un-indexed pip package call",
			files: map[string]string{
				"app/client.py": `import requests

def fetch():
    requests.get("/health")
`,
			},
			callerID:        "NODE::[function]::[fetch]::[app/client.py]::[3]::[0]::[PkgName:app]::[ArgCount:0]",
			wantSyntheticID: externalCallNodeID("dep", "requests"),
			wantEcosystem:   "dep",
			wantImportPath:  "requests",
		},
		{
			name: "go stdlib call is filtered as noise",
			files: map[string]string{
				"svc/log.go": `package main

import "fmt"

func Log() {
	fmt.Println("hello")
}`,
			},
			callerID:  "NODE::[function]::[Log]::[svc/log.go]::[5]::[0]::[PkgName:main]::[ArgCount:0]",
			noiseOnly: true,
		},
		{
			name: "python stdlib call is filtered as noise",
			files: map[string]string{
				"app/env.py": `import os

def home():
    os.getenv("HOME")
`,
			},
			callerID:  "NODE::[function]::[home]::[app/env.py]::[3]::[0]::[PkgName:app]::[ArgCount:0]",
			noiseOnly: true,
		},
		{
			name: "node core module call is filtered as noise",
			files: map[string]string{
				"web/disk.ts": `import fs from "node:fs";
export function read(): void {
  fs.readFileSync("/etc/hosts");
}`,
			},
			callerID:  "NODE::[function]::[read]::[web/disk.ts]::[2]::[0]",
			noiseOnly: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Option OFF
			gOff := buildMultiLangGraph(t, tc.files)
			resolver.New(gOff).ResolveAll()
			nodesAfterResolve := gOff.NodeCount()
			edgesAfterResolve := gOff.EdgeCount()
			synthesizedOff := SynthesizeExternalCalls(gOff, false)
			assert.Zero(t, synthesizedOff, "option OFF must synthesize nothing")
			assert.Equal(t, nodesAfterResolve, gOff.NodeCount(), "option OFF must not add any node")
			assert.Equal(t, edgesAfterResolve, gOff.EdgeCount(), "option OFF must not add any edge")
			for _, to := range callTargetsFrom(gOff, tc.callerID) {
				assert.NotContains(t, to, externalCallPrefix, "option OFF must leave call edges off synthetic nodes")
			}

			// Option ON
			gOn := buildMultiLangGraph(t, tc.files)
			synthesizedOn := resolveAndSynthesize(gOn, true)

			if tc.noiseOnly {
				assert.Zero(t, synthesizedOn, "noise filter must exclude builtin/stdlib calls")
				for _, to := range callTargetsFrom(gOn, tc.callerID) {
					assert.NotContains(t, to, externalCallPrefix, "a builtin/stdlib call must not gain a synthetic node")
				}
				return
			}

			require.Positive(t, synthesizedOn, "a genuine external call must be synthesized with the option ON")

			node := gOn.GetNode(tc.wantSyntheticID)
			require.NotNil(t, node, "synthetic external node must be added")
			assert.Equal(t, basetypes.KindModule, node.Kind)
			assert.Equal(t, tc.wantImportPath, node.Name)
			assert.Equal(t, true, node.Meta["synthetic"])
			assert.Equal(t, true, node.Meta["external_call"])
			assert.Equal(t, tc.wantEcosystem, node.Meta["ecosystem"])
			assert.Equal(t, tc.wantImportPath, node.Meta["import_path"])

			targets := callTargetsFrom(gOn, tc.callerID)
			assert.Contains(t, targets, tc.wantSyntheticID, "the call edge must retarget onto the synthetic node")
			require.NotEmpty(t, gOn.GetInEdges(tc.wantSyntheticID), "synthetic node must see the inbound call edge")

			edge := firstOutEdgeByKind(gOn, tc.callerID, basetypes.EdgeCalls)
			require.NotNil(t, edge)
			assert.Equal(t, tc.wantSyntheticID, edge.To)
			assert.Equal(t, true, edge.Meta["external_call"])
			assert.Equal(t, basetypes.OriginTextMatched, edge.Origin)
		})
	}
}

func TestSynthesizeExternalCalls_Idempotent(t *testing.T) {
	files := map[string]string{
		"web/api.ts": `import axios from "axios";
export function fetchUser(): void {
  axios.get("/user");
}`,
	}
	g := buildMultiLangGraph(t, files)
	resolver.New(g).ResolveAll()

	first := SynthesizeExternalCalls(g, true)
	nodesAfterFirst := g.NodeCount()
	second := SynthesizeExternalCalls(g, true)
	third := SynthesizeExternalCalls(g, true)

	assert.Equal(t, 1, first)
	assert.Equal(t, first, second, "re-run must report the same count")
	assert.Equal(t, first, third)
	assert.Equal(t, nodesAfterFirst, g.NodeCount(), "re-run must not add a duplicate synthetic node")

	syntheticID := externalCallNodeID("dep", "axios")
	require.Len(t, g.GetInEdges(syntheticID), 1, "re-run must not accrete a duplicate inbound edge")
}

func TestSynthesizeExternalCalls_DisabledByDefault(t *testing.T) {
	files := map[string]string{
		"app/client.py": `import requests

def fetch():
    requests.get("/health")
`,
	}
	g := buildMultiLangGraph(t, files)
	resolver.New(g).ResolveAll()

	nodesBefore := g.NodeCount()
	edgesBefore := g.EdgeCount()
	synthesized := SynthesizeExternalCalls(g, false)

	assert.Zero(t, synthesized)
	assert.Equal(t, nodesBefore, g.NodeCount(), "default-off must add no node")
	assert.Equal(t, edgesBefore, g.EdgeCount(), "default-off must add no edge")
}

func TestParseExternalCallTarget(t *testing.T) {
	depFn := func(name, pkg string) string {
		return basetypes.ToNode{
			NodeKind: basetypes.KindFunction, Name: name, PkgName: pkg,
			Source: basetypes.SourceExt, IsResolved: true,
		}.ToString()
	}
	stdFn := func(name, pkg string) string {
		return basetypes.ToNode{
			NodeKind: basetypes.KindFunction, Name: name, PkgName: pkg,
			Source: basetypes.SourceStd, IsResolved: true,
		}.ToString()
	}
	cases := []struct {
		target        string
		wantOK        bool
		wantEcosystem string
		wantPath      string
	}{
		{depFn("Baz", "github.com/foo/bar"), true, "dep", "github.com/foo/bar"},
		{depFn("get", "axios"), true, "dep", "axios"},
		{depFn("call", "@acme/svc-client"), true, "dep", "@acme/svc-client"},
		{stdFn("Sprintf", "fmt"), true, "stdlib", "fmt"},
		{stdFn("Println", "fmt"), true, "stdlib", "fmt"},
		{"ext::github.com/foo/bar::Baz", false, "", ""},
		{"ext::axios::get", false, "", ""},
		{"ext::@acme/svc-client::call", false, "", ""},
		{"ext::lodash", false, "", ""},
		{"dep::github.com/foo/bar::Baz", false, "", ""},
		{"std::axios::get", false, "", ""},
		{"std::@acme/svc-client::call", false, "", ""},
		{"pkg/foo.go::Bar", false, "", ""},
		{"UNRS::Foo", false, "", ""},
		{"UNRS::*.foo", false, "", ""},
		{"builtin::js::array::push", false, "", ""},
		{basetypes.SourceExt + "::", false, "", ""},
		{"std::axios", false, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.target, func(t *testing.T) {
			eco, path, ok := parseExternalCallTarget(tc.target)
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantEcosystem, eco)
			assert.Equal(t, tc.wantPath, path)
		})
	}
}

func TestIsLanguageStdlib(t *testing.T) {
	cases := []struct {
		lang string
		path string
		want bool
	}{
		{"go", "fmt", true},
		{"go", "net/http", true},
		{"go", "encoding/json", true},
		{"go", "github.com/stripe/stripe-go", false},
		{"go", "gopkg.in/yaml.v3", false},
		{"python", "os", true},
		{"python", "os.path", true},
		{"python", "collections", true},
		{"python", "requests", false},
		{"python", "numpy", false},
		{"javascript", "fs", true},
		{"typescript", "node:crypto", true},
		{"typescript", "stream/promises", true},
		{"typescript", "axios", false},
		{"typescript", "@acme/billing-client", false},
		{"rust", "std", true},
		{"rust", "core::mem", true},
		{"rust", "tokio", false},
		{"", "anything", false},
	}
	for _, tc := range cases {
		t.Run(tc.lang+":"+tc.path, func(t *testing.T) {
			assert.Equal(t, tc.want, isLanguageStdlib(tc.lang, tc.path))
		})
	}
}

// =============================================================================
// Tests: attributeGoExternalCalls (from external_call_attribution_test.go)
// =============================================================================

var (
	_stdlibSprintfID = basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Sprintf", PkgName: "fmt",
		Source: basetypes.SourceStd, Language: "go", IsResolved: true,
	}.ToString()

	_stdlibFmtModuleID = basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "fmt", PkgName: "fmt",
		Source: basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()

	_stdlibJSONModuleID = basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "json", PkgName: "encoding/json",
		Source: basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()

	_stdlibOSOpenID = basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Open", PkgName: "os",
		Source: basetypes.SourceStd, Language: "go", IsResolved: true,
	}.ToString()

	_stdlibOSModuleID = basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "os", PkgName: "os",
		Source: basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()

	_depAssertTrueID = basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "True",
		PkgName: "github.com/stretchr/testify/assert",
		Source:  basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()

	_depAssertModuleID = basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "assert",
		PkgName: "github.com/stretchr/testify/assert",
		Source:  basetypes.SourceExt, Language: "go", IsResolved: true,
	}.ToString()
)

func TestAttributeGoExternalCalls_StdlibFunctionMaterialised(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: owner, To: _stdlibSprintfID, Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 5})

	attributeGoExternalCalls(g)

	sym := g.GetNode(_stdlibSprintfID)
	require.NotNil(t, sym, "stdlib symbol must be materialised as a node")
	assert.Equal(t, basetypes.KindFunction, sym.Kind)
	assert.Equal(t, "Sprintf", sym.Name)
	assert.Equal(t, "go", sym.Language)
	assert.Equal(t, true, sym.Meta["is_external"])
	assert.Equal(t, "fmt", sym.Meta["module_path"])
	assert.Equal(t, "stdlib", sym.Meta["module_role"])

	mod := g.GetNode(_stdlibFmtModuleID)
	require.NotNil(t, mod, "module parent must be materialised")
	assert.Equal(t, basetypes.KindModule, mod.Kind)
	assert.Equal(t, "fmt", mod.Name)
	assert.Equal(t, "stdlib", mod.Meta["role"])
	assert.Equal(t, "go", mod.Meta["ecosystem"])

	var foundLink bool
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		if e.From == _stdlibSprintfID && e.To == _stdlibFmtModuleID {
			foundLink = true
		}
	}
	assert.True(t, foundLink, "symbol must be linked to its module via EdgeMemberOf")
}

func TestAttributeGoExternalCalls_DepUsesFullImportPath(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	depTrueToNode := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "True",
		PkgName: "github.com/stretchr/testify/assert",
		Source:  basetypes.SourceExt, Language: "go", IsResolved: true,
	}
	g.AddEdge(&basetypes.Edge{From: owner, To: depTrueToNode.ToString(), Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 7})

	attributeGoExternalCalls(g)

	sym := g.GetNode(_depAssertTrueID)
	require.NotNil(t, sym)
	assert.Equal(t, "True", sym.Name)
	assert.Equal(t, "github.com/stretchr/testify/assert", sym.Meta["module_path"])
	assert.Equal(t, "external", sym.Meta["module_role"])

	mod := g.GetNode(_depAssertModuleID)
	require.NotNil(t, mod)
	assert.Equal(t, "assert", mod.Name, "module name must be the last path segment, not the full import path")
	assert.Equal(t, "external", mod.Meta["role"])
}

func TestAttributeGoExternalCalls_ModuleNodeSharedAcrossSymbols(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	for _, sym := range []string{"Marshal", "Unmarshal", "RawMessage"} {
		targetID := basetypes.ToNode{
			NodeKind: basetypes.KindFunction, Name: sym, PkgName: "encoding/json",
			Source: basetypes.SourceStd, Language: "go", IsResolved: true,
		}.ToString()
		g.AddEdge(&basetypes.Edge{
			From: owner, To: targetID,
			Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 1,
		})
	}

	attributeGoExternalCalls(g)

	count := 0
	for n := range g.NodesByKind(basetypes.KindModule) {
		if n.ID == _stdlibJSONModuleID {
			count++
		}
	}
	assert.Equal(t, 1, count, "exactly one KindModule per import path")
}

func TestAttributeGoExternalCalls_IdempotentOnRerun(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: owner, To: _stdlibOSOpenID, Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 1})

	attributeGoExternalCalls(g)
	attributeGoExternalCalls(g)

	syms := 0
	for n := range g.NodesByKind(basetypes.KindFunction) {
		if n.ID == _stdlibOSOpenID {
			syms++
		}
	}
	assert.Equal(t, 1, syms, "second pass must not duplicate the symbol node")

	memberEdges := 0
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		if e.From == _stdlibOSOpenID && e.To == _stdlibOSModuleID {
			memberEdges++
		}
	}
	assert.Equal(t, 1, memberEdges, "second pass must not duplicate the membership edge")
}

func TestAttributeGoExternalCalls_NonExternEdgesIgnored(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "pkg/bar.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "pkg/bar.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: owner, To: "pkg/bar.go::Helper", Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 1})
	g.AddEdge(&basetypes.Edge{From: owner, To: "UNRS::doSomething", Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 2})

	before := []string{}
	for n := range g.NodesByKind(basetypes.KindModule) {
		before = append(before, n.ID)
	}
	attributeGoExternalCalls(g)
	after := []string{}
	for n := range g.NodesByKind(basetypes.KindModule) {
		after = append(after, n.ID)
	}
	assert.Equal(t, before, after, "no module nodes should be created when there are no extern-prefixed targets")
}

// =============================================================================
// Tests: NewAttributeGoExternalCallsResolver
// =============================================================================

func TestNewAttributeGoExternalCallsResolver(t *testing.T) {
	r := NewAttributeGoExternalCallsResolver()
	assert.Equal(t, "attribute-go-external-calls", r.Name())

	g := graph_memory.New()
	owner := "pkg/foo.go::F"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "F", FilePath: "pkg/foo.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: owner, To: _stdlibSprintfID, Kind: basetypes.EdgeCalls, SourceFile: "pkg/foo.go", Line: 5})

	count := r.Run(g)
	assert.Positive(t, count, "Run must materialise nodes and return positive count")
	assert.NotNil(t, g.GetNode(_stdlibSprintfID), "symbol node must be materialised")
	assert.NotNil(t, g.GetNode(_stdlibFmtModuleID), "module node must be materialised")
}
