package rulecheck

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/golang"
)

// TestRuleCheckPreservesDeclarationRanges compares single-file and indexed sample projections.
func TestRuleCheckPreservesDeclarationRanges(t *testing.T) {
	const source = "package p\nfunc run() { }\n"
	extracted, err := golang.NewGoExtractor().Extract("main.go", []byte(source), nil)
	require.NoError(t, err)
	if extracted.Tree != nil {
		defer extracted.Tree.Close()
	}
	nodes := nodesFromExtraction(extracted, &Result{})
	indexed, err := indexSampleProject(t.Context(), []SampleFile{{Path: "main.go", Code: []byte(source)}})
	require.NoError(t, err)
	for _, current := range []struct {
		name    string
		indexed bool
	}{{"file", false}, {"project", true}} {
		t.Run(current.name, func(t *testing.T) {
			projections := nodes
			if current.indexed {
				projections = indexed
			}
			for _, node := range projections {
				if node.Name != "run" {
					continue
				}
				require.Equal(t, 2, node.StartLine)
				require.Equal(t, 1, node.StartCol)
				require.Equal(t, 2, node.EndLine)
				require.Equal(t, 15, node.EndCol)
				return
			}
			t.Fatal("missing function projection")
		})
	}
	// Declaration target IDs carry their own known column, never the caller's column.
	target := basetypes.ToNode{Name: "target", NodeKind: basetypes.KindFunction, FilePath: "lib.go", StartLine: 8, StartCol: 17, IsResolved: true}
	projected := nodesFromExtraction(&basetypes.ExtractionResult{Edges: []*basetypes.Edge{{To: target.ToNodeID(), SourceCol: 3}}}, &Result{})
	require.Len(t, projected, 1)
	require.Equal(t, 17, projected[0].StartCol)
}
