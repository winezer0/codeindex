package indexer_test

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func findNode(graph graph_store.ContextReader, kind basetypes.NodeKind, name, pkgName string) *basetypes.Node {
	for _, node := range graph_testutil.AllNodesNoT(context.Background(), graph) {
		if node != nil && node.Kind == kind && node.Name == name && node.PkgName == pkgName {
			return node
		}
	}
	return nil
}
