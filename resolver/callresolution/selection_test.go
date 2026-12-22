package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestSelectionFunctions verifies callable, target-kind, type, and namespace selection.
func TestSelectionFunctions(t *testing.T) {
	function := &basetypes.Node{ID: "function", Kind: basetypes.KindFunction}
	method := &basetypes.Node{ID: "method", Kind: basetypes.KindMethod}
	closure := &basetypes.Node{ID: "closure", Kind: basetypes.KindClosure}
	typeNode := &basetypes.Node{ID: "type", Kind: basetypes.KindType}
	interfaceNode := &basetypes.Node{ID: "interface", Kind: basetypes.KindInterface}
	nodes := []*basetypes.Node{nil, function, method, closure, typeNode, interfaceNode}
	if got := FilterCallableNodes(nodes, func(node *basetypes.Node) bool { return node.ID != "method" }); len(got) != 2 || got[0] != function || got[1] != closure {
		t.Fatalf("FilterCallableNodes() = %#v", got)
	}
	if got := FilterTargetKind(nodes, basetypes.KindMethod); len(got) != 1 || got[0] != method {
		t.Fatalf("FilterTargetKind() = %#v", got)
	}
	if got := FilterTargetKind(nodes, basetypes.KindType); len(got) != len(nodes) {
		t.Fatalf("FilterTargetKind(type) = %#v", got)
	}
	if got := FilterTypeNodes(nodes); len(got) != 2 || got[0] != typeNode || got[1] != interfaceNode {
		t.Fatalf("FilterTypeNodes() = %#v", got)
	}
}

// TestSameMethodSetNamespace verifies scope, repository, package, and directory boundaries.
func TestSameMethodSetNamespace(t *testing.T) {
	tests := []struct {
		name        string
		left, right *basetypes.Node
		want        bool
	}{
		{name: "nil"},
		{name: "scope mismatch", left: &basetypes.Node{ScopeID: "a"}, right: &basetypes.Node{ScopeID: "b"}},
		{name: "workspace mismatch", left: &basetypes.Node{WorkspaceID: "a", RepoPrefix: "repo", PkgName: "api"}, right: &basetypes.Node{WorkspaceID: "b", RepoPrefix: "repo", PkgName: "api"}},
		{name: "workspace missing on one side", left: &basetypes.Node{WorkspaceID: "a", RepoPrefix: "repo", PkgName: "api"}, right: &basetypes.Node{RepoPrefix: "repo", PkgName: "api"}},
		{name: "legacy workspace", left: &basetypes.Node{WorkspaceID: "a", RepoPrefix: "repo", PkgName: "api"}, right: &basetypes.Node{WorkspaceID: "a", RepoPrefix: "repo", PkgName: "api"}, want: true},
		{name: "repository mismatch", left: &basetypes.Node{RepoPrefix: "a"}, right: &basetypes.Node{RepoPrefix: "b"}},
		{name: "package", left: &basetypes.Node{PkgName: "api"}, right: &basetypes.Node{PkgName: "api"}, want: true},
		{name: "rust same Cargo target", left: rustTargetNode("lib\x00api\x00src/lib.rs", basetypes.RustCrateTargetResolved), right: rustTargetNode("lib\x00api\x00src/lib.rs", basetypes.RustCrateTargetResolved), want: true},
		{name: "rust separate Cargo targets", left: rustTargetNode("lib\x00api\x00src/lib.rs", basetypes.RustCrateTargetResolved), right: rustTargetNode("bin\x00api\x00src/main.rs", basetypes.RustCrateTargetResolved)},
		{name: "rust ambiguous target remains separate", left: rustTargetNode("", basetypes.RustCrateTargetAmbiguous), right: rustTargetNode("", basetypes.RustCrateTargetAmbiguous)},
		{name: "directory", left: &basetypes.Node{FilePath: `src\api\a.go`}, right: &basetypes.Node{FilePath: "src/api/b.go"}, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := SameMethodSetNamespace(test.left, test.right); got != test.want {
				t.Fatalf("SameMethodSetNamespace() = %t, want %t", got, test.want)
			}
		})
	}
}

func rustTargetNode(targetID string, state basetypes.RustCrateTargetState) *basetypes.Node {
	return &basetypes.Node{
		Language: basetypes.LanguageRust, ScopeID: "scope", PkgName: "api",
		Meta: map[string]any{basetypes.MetaRustTargetID: targetID, basetypes.MetaRustTargetState: string(state)},
	}
}
