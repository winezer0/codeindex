package identity

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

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
		{name: "missing path", node: &basetypes.Node{Kind: basetypes.KindFile}},
		{name: "absolute", node: &basetypes.Node{Kind: basetypes.KindFile, FilePath: "/go.mod"}},
		{name: "windows absolute", node: &basetypes.Node{Kind: basetypes.KindFile, FilePath: "C:/go.mod"}},
		{name: "external", node: &basetypes.Node{Kind: basetypes.KindFile, FilePath: "go.mod", ResolutionState: basetypes.ResolutionExternal}},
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
