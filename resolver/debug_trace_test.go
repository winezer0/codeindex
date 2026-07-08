package resolver

import (
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/typescript"
)

func TestDebug_VerifyFix(t *testing.T) {
	// Test 1: Internal method call - should resolve correctly
	{
		files := map[string]string{
			"svc/api.ts": `function doWork(): number { return 1; }
export const api = {
  process(): number { return doWork(); },
};
function caller(): void {
  api.process();
}
`,
		}
		g := loadGraphTS(t, files)
		New(g).ResolveAll()

		callerID := "NODE::[function]::[caller]::[svc/api.ts]::[5]::[0]"
		fmt.Printf("Internal method call test:\n")
		fmt.Printf("  callerID: %s\n", callerID)
		for _, e := range g.GetOutEdges(callerID) {
			fmt.Printf("  OUT: to=%s kind=%s line=%d\n", e.To, e.Kind, e.Line)
		}
		result := debugCallEdgeTo(g, callerID, 6)
		fmt.Printf("  callEdgeTo(caller, 6) = %q\n", result)
		if result == "" {
			t.Error("FAIL: no call edge found at all (internal method call)")
		} else {
			want := "NODE::[method]::[process]::[svc/api.ts]::[3]::[0]"
			if result == want {
				fmt.Printf("  PASS: resolved to expected target\n")
			} else {
				t.Errorf("FAIL: resolved to %q, want %q", result, want)
			}
		}
	}

	// Test 2: External npm call - should produce dep:: or stdlib:: target
	{
		files := map[string]string{
			"web/api.ts": `import axios from "axios";
export function fetchUser(): void {
  axios.get("/user");
}`,
		}
		g := loadGraphTS(t, files)
		New(g).ResolveAll()

		fetchUserID := "NODE::[function]::[fetchUser]::[web/api.ts]::[2]::[0]"
		fmt.Printf("\nExternal npm call test:\n")
		fmt.Printf("  callerID: %s\n", fetchUserID)
		for _, e := range g.GetOutEdges(fetchUserID) {
			fmt.Printf("  OUT: to=%s kind=%s line=%d\n", e.To, e.Kind, e.Line)
		}

		synthesized := SynthesizeExternalCalls(g, true)
		fmt.Printf("  SynthesizeExternalCalls returned: %d\n", synthesized)
		if synthesized <= 0 {
			hasDep := false
			for _, e := range g.AllEdges() {
				if isExternalCandidateTarget(e.To) {
					fmt.Printf("  CANDIDATE: to=%s kind=%s\n", e.To, e.Kind)
					hasDep = true
				}
			}
			if !hasDep {
				t.Error("FAIL: no dep:: or stdlib:: targets found at all")
			}
		}
	}
}

func loadGraphTS(t *testing.T, files map[string]string) *graph_memory.Graph {
	t.Helper()
	g := graph_memory.New()
	ts := typescript.NewTypeScriptExtractor()
	for path, src := range files {
		r, err := ts.Extract(path, []byte(src))
		if err != nil {
			t.Fatalf("extract: %v", err)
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

func debugCallEdgeTo(g *graph_memory.Graph, fromID string, line int) string {
	for _, e := range g.GetOutEdges(fromID) {
		if (e.Kind == basetypes.EdgeCalls || e.Kind == basetypes.EdgeReferences) && e.Line == line {
			return e.To
		}
	}
	return ""
}
