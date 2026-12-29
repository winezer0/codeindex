package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestStdlibJavaAuditInheritedBoundary preserves a real inherited-name uncertainty independently from direct controller calls.
func TestStdlibJavaAuditInheritedBoundary(t *testing.T) {
	root, err := testfixture.Path("others/stdlib-contract-audit/java")
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				var controllerID, servletID string
				for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
					if !basetypes.IsCallableNodeKind(node.Kind) {
						continue
					}
					if node.Name == "command" {
						controllerID = node.ID
					}
					if node.Name == "doGet" {
						servletID = node.ID
					}
				}
				require.NotEmpty(t, controllerID)
				require.NotEmpty(t, servletID)
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				controller, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: controllerID, Depth: 1})
				require.NoError(t, err)
				var targets []string
				for _, node := range controller.Nodes {
					targets = append(targets, node.QualName)
				}
				require.Contains(t, targets, "java.lang.Runtime.exec")
				servlet, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: servletID, Depth: 1})
				require.NoError(t, err)
				var boundaries []string
				for _, node := range servlet.Nodes {
					require.NotEqual(t, "java.lang.Runtime.exec", node.QualName)
				}
				for _, boundary := range servlet.Boundaries {
					boundaries = append(boundaries, boundary.CallName)
				}
				require.Contains(t, boundaries, "getRuntime")
				require.Contains(t, boundaries, "exec")
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
