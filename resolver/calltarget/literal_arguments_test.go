package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// TestNilLiteralPackageEvidence checks sibling declarations, incomplete packages and revalidation.
func TestNilLiteralPackageEvidence(t *testing.T) {
	for _, sample := range []struct {
		name                   string
		complete, shadow, want bool
	}{
		{"complete absence", true, false, true},
		{"sibling declaration", true, true, false},
		{"incomplete inventory", false, false, false},
	} {
		t.Run(sample.name, func(t *testing.T) {
			at := basetypes.LexicalPosition{Line: 1, Column: 1}
			end := basetypes.LexicalPosition{Line: 5, Column: 1}
			snapshot := &basetypes.LexicalSnapshot{Version: basetypes.LexicalVersion, Complete: sample.complete,
				Scopes: []basetypes.LexicalScopeFact{{ID: 1, Kind: basetypes.LexicalFile, Start: at, End: end}}}
			if sample.shadow {
				snapshot.Bindings = []basetypes.LexicalBindingFact{{Name: basetypes.GoNilLiteral, Kind: basetypes.LexicalVariable, ScopeID: 1, Declaration: at, VisibleFrom: at, InitializedAt: &at}}
			}
			index, err := lexical.New(snapshot)
			require.NoError(t, err)
			pkg := lexical.NewPackage()
			pkg.AddFile("sibling.go", index)
			caller := &basetypes.Node{ID: "caller", ScopeID: "scope", PkgName: "p", FilePath: "caller.go", Language: basetypes.LanguageGo}
			key := lexicalPackageIdentity(caller.ScopeID, caller.FilePath, caller.PkgName, caller.Language)
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, lexical: &lexicalContext{packages: map[lexicalPackageKey]*lexicalPackage{key: pkg}}}
			call := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath,
				To:   (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Get", Language: caller.Language}).InitToNodeID(),
				Meta: map[string]any{basetypes.MetaCallNilArguments: []string{"1"}, basetypes.MetaCallNilBuiltinProven: true}}
			refreshLiteralArguments(ctx, call)
			require.Equal(t, sample.want, basetypes.CallArgumentIsLiteral(call.Meta, 1))
			require.False(t, refreshLiteralArguments(ctx, call), "revalidation must be idempotent")
			require.Equal(t, sample.want, refreshLiteralArguments(nil, call))
			require.False(t, basetypes.CallArgumentIsLiteral(call.Meta, 1))
		})
	}
}
