package identity

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestClassifySourceCallables verifies that only proven source callables change.
func TestClassifySourceCallables(t *testing.T) {
	tests := []struct {
		name string
		file string
		edit func(*basetypes.Node)
		want basetypes.ModuleClass
	}{
		{name: "function", want: basetypes.ModuleLocalProject},
		{name: "method", edit: func(n *basetypes.Node) { n.Kind = basetypes.KindMethod }, want: basetypes.ModuleLocalProject},
		{name: "normalized", file: "./src/main.go", want: basetypes.ModuleLocalProject},
		{name: "local standard name", edit: func(n *basetypes.Node) { n.Name = "Println" }, want: basetypes.ModuleLocalProject},
		{name: "local dependency name", edit: func(n *basetypes.Node) { n.Name = "Write" }, want: basetypes.ModuleLocalProject},
		{name: "different file", edit: func(n *basetypes.Node) { n.FilePath = "other.go" }},
		{name: "missing location", edit: func(n *basetypes.Node) { n.StartLine = 0 }},
		{name: "missing path", edit: func(n *basetypes.Node) { n.FilePath = "" }},
		{name: "file", edit: func(n *basetypes.Node) { n.Kind = basetypes.KindFile }},
		{name: "closure", edit: func(n *basetypes.Node) { n.Kind = basetypes.KindClosure }},
		{name: "external", edit: func(n *basetypes.Node) { n.ResolutionState = basetypes.ResolutionExternal }},
		{name: "http boundary", edit: func(n *basetypes.Node) { n.CallBoundaryKind = basetypes.CallBoundaryHTTP }},
		{name: "generated declaration", edit: func(n *basetypes.Node) { n.DeclarationOrigin = basetypes.DeclarationGenerated }},
		{name: "synthetic declaration", edit: func(n *basetypes.Node) { n.DeclarationOrigin = basetypes.DeclarationSynthetic }},
		{name: "inline declaration", edit: func(n *basetypes.Node) { n.DeclarationOrigin = basetypes.DeclarationInline }},
		{name: "outside repository", file: "../src/main.go"},
		{name: "absolute source", file: "/src/main.go"},
		{name: "windows absolute source", file: "C:/src/main.go"},
		{name: "synthetic source", file: "UNRS::Run"},
	}
	for _, class := range []basetypes.ModuleClass{basetypes.ModuleLocalProject, basetypes.ModuleWorkspace, basetypes.ModuleStandardLibrary, basetypes.ModuleSystem, basetypes.ModuleDependency, basetypes.ModuleGenerated} {
		tests = append(tests, struct {
			name string
			file string
			edit func(*basetypes.Node)
			want basetypes.ModuleClass
		}{name: "preserve " + string(rune('0'+class)), edit: func(n *basetypes.Node) { n.ModuleClass = class }, want: class})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", FilePath: "src/main.go", StartLine: 1}
			if tt.edit != nil {
				tt.edit(node)
			}
			before := *node
			file := tt.file
			if file == "" {
				file = "src/main.go"
			}
			ClassifySourceCallables([]*basetypes.Node{nil, node}, file)
			before.ModuleClass = tt.want
			if !reflect.DeepEqual(*node, before) {
				t.Fatalf("node = %+v, want %+v", *node, before)
			}
			ClassifySourceCallables([]*basetypes.Node{node}, file)
			if !reflect.DeepEqual(*node, before) {
				t.Fatal("classification is not idempotent")
			}
		})
	}
	unknown := &basetypes.Node{Kind: basetypes.KindFunction, FilePath: "src/main.go", StartLine: 1}
	ClassifySourceCallables([]*basetypes.Node{unknown}, "")
	if unknown.ModuleClass != basetypes.ModuleUnknown {
		t.Fatal("missing parser source context must remain unknown")
	}
}
