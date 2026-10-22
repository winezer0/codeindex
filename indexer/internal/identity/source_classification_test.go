package identity

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestClassifySourceNodes verifies that only proven parser declarations change.
func TestClassifySourceNodes(t *testing.T) {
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
		{name: "file without line", edit: func(n *basetypes.Node) { n.Kind = basetypes.KindFile; n.StartLine = 0 }, want: basetypes.ModuleLocalProject},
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
	for _, kind := range []basetypes.NodeKind{
		basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure,
		basetypes.KindType, basetypes.KindInterface, basetypes.KindField,
		basetypes.KindVariable, basetypes.KindConstant, basetypes.KindEnumMember,
		basetypes.KindParam, basetypes.KindLocal, basetypes.KindGenericParam, basetypes.KindMacro,
	} {
		tests = append(tests, struct {
			name string
			file string
			edit func(*basetypes.Node)
			want basetypes.ModuleClass
		}{name: "source " + string(kind), edit: func(n *basetypes.Node) { n.Kind = kind }, want: basetypes.ModuleLocalProject})
		tests = append(tests, struct {
			name string
			file string
			edit func(*basetypes.Node)
			want basetypes.ModuleClass
		}{name: "unlocated " + string(kind), edit: func(n *basetypes.Node) { n.Kind = kind; n.StartLine = 0 }})
	}
	for _, kind := range []basetypes.NodeKind{
		basetypes.KindPackage, basetypes.KindModule, basetypes.KindEvent,
		basetypes.KindContract, basetypes.KindConfigKey, basetypes.KindString,
		basetypes.KindTable, basetypes.KindResource,
	} {
		tests = append(tests, struct {
			name string
			file string
			edit func(*basetypes.Node)
			want basetypes.ModuleClass
		}{name: "excluded " + string(kind), edit: func(n *basetypes.Node) { n.Kind = kind }})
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
			ClassifySourceNodes([]*basetypes.Node{nil, node}, file)
			before.ModuleClass = tt.want
			if !reflect.DeepEqual(*node, before) {
				t.Fatalf("node = %+v, want %+v", *node, before)
			}
			ClassifySourceNodes([]*basetypes.Node{node}, file)
			if !reflect.DeepEqual(*node, before) {
				t.Fatal("classification is not idempotent")
			}
		})
	}
	unknown := &basetypes.Node{Kind: basetypes.KindFunction, FilePath: "src/main.go", StartLine: 1}
	ClassifySourceNodes([]*basetypes.Node{unknown}, "")
	if unknown.ModuleClass != basetypes.ModuleUnknown {
		t.Fatal("missing parser source context must remain unknown")
	}
}

// TestClassifyDiscoveredFile checks the dedicated producer boundary without lines.
func TestClassifyDiscoveredFile(t *testing.T) {
	for _, tt := range []struct {
		name string
		node *basetypes.Node
		want basetypes.ModuleClass
	}{
		{name: "nil"},
		{name: "manifest", node: &basetypes.Node{Kind: basetypes.KindFile, FilePath: "go.mod"}, want: basetypes.ModuleLocalProject},
		{name: "member", node: &basetypes.Node{Kind: basetypes.KindFile, FilePath: "packages/app/package.json"}, want: basetypes.ModuleLocalProject},
		{name: "module", node: &basetypes.Node{Kind: basetypes.KindModule, FilePath: "go.mod"}},
		{name: "outside", node: &basetypes.Node{Kind: basetypes.KindFile, FilePath: "../go.mod"}},
		{name: "generated", node: &basetypes.Node{Kind: basetypes.KindFile, FilePath: "go.mod", DeclarationOrigin: basetypes.DeclarationGenerated}},
		{name: "explicit", node: &basetypes.Node{Kind: basetypes.KindFile, FilePath: "go.mod", ModuleClass: basetypes.ModuleWorkspace}, want: basetypes.ModuleWorkspace},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ClassifyDiscoveredFile(tt.node)
			if tt.node != nil && tt.node.ModuleClass != tt.want {
				t.Fatalf("module class = %v, want %v", tt.node.ModuleClass, tt.want)
			}
		})
	}
}
