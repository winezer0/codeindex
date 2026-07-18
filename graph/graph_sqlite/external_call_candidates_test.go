package graph_sqlite_test

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestExternalCallCandidateEdges verifies canonical external-edge pushdown selection.
func TestExternalCallCandidateEdges(t *testing.T) {
	s := openTestStore(t)

	add := func(from, to, source string, kind basetypes.EdgeKind) {
		s.AddEdge(&basetypes.Edge{From: from, To: to, Source: source, Kind: kind, SourceFile: "a.go", Line: 1})
	}
	external := func(name, pkg string) string {
		return basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: name, PkgName: pkg, Ecosys: basetypes.SourceDep, IsResolved: true}.ToNodeID()
	}
	// External terminals — should be selected.
	add("a.go::f", external("Z", "github.com/x/y"), basetypes.SourceDep, basetypes.EdgeCalls)
	add("a.go::f", external("Sprintf", "fmt"), basetypes.SourceStd, basetypes.EdgeCalls)
	add("a.go::f", external("Get", "net/http"), basetypes.SourceStd, basetypes.EdgeCalls) // per-repo-prefixed stdlib form
	add("a.go::f", external("api", "svc.internal/api"), basetypes.SourceDep, basetypes.EdgeReferences)
	// Non-candidates — must NOT be selected.
	add("a.go::f", "a.go::resolvedCallee", "", basetypes.EdgeCalls)                           // ordinary resolved call
	add("a.go::f", "UNRS::SomeName", "", basetypes.EdgeCalls)                                 // bare unresolved (no import evidence)
	add("a.go::f", "a.go::SomeType", "", basetypes.EdgeImplements)                            // not a call/ref edge
	add("a.go::f", external("Z", "github.com/x/y"), basetypes.SourceDep, basetypes.EdgeTests) // dep target but wrong kind

	got := map[string]bool{}
	for _, e := range s.ExternalCallCandidateEdges() {
		got[e.To] = true
	}

	want := []string{
		external("Z", "github.com/x/y"),
		external("Sprintf", "fmt"),
		external("Get", "net/http"),
		external("api", "svc.internal/api"),
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("ExternalCallCandidateEdges missing external terminal %q", w)
		}
	}
	notWant := []string{"a.go::resolvedCallee", "UNRS::SomeName", "a.go::SomeType"}
	for _, nw := range notWant {
		if got[nw] {
			t.Errorf("ExternalCallCandidateEdges wrongly selected non-candidate %q", nw)
		}
	}
	// The EdgeImplements/EdgeTests rows share targets with selected ones
	// but must not inflate the count via the wrong kind: exactly the 4
	// distinct external targets above, all from calls/references kinds.
	if len(got) != len(want) {
		t.Errorf("selected %d distinct targets, want %d: %v", len(got), len(want), got)
	}
}
