package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestStdlibPythonOriginalSinkEvidence preserves the actual call syntax independently of unknown flow proof.
func TestStdlibPythonOriginalSinkEvidence(t *testing.T) {
	root, err := testfixture.Path("others/stdlib-contract-audit/python")
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				service, err := queryserv.NewServiceWithRoot(store, root)
				require.NoError(t, err)
				defer func() { require.NoError(t, service.CloseSourceOperations()) }()
				result, err := service.SourceOperations(t.Context(), toolscontract.SourceOperationsRequest{FilePath: "app.py", AllowedPaths: []string{"app.py"}, StartLine: 12, EndLine: 12})
				require.NoError(t, err)
				require.Empty(t, result.Gaps)
				var found bool
				for _, operation := range result.Operations {
					for _, call := range operation.Calls {
						if call.Call.Text != `open(path, "rb")` {
							continue
						}
						found = true
						require.Equal(t, 12, call.Call.StartLine)
						require.Equal(t, 12, call.Call.EndLine)
						require.Positive(t, call.Call.StartCol)
						require.Len(t, call.Arguments, 2)
						require.Equal(t, "path", call.Arguments[0].Expression.Text)
						require.Equal(t, 1, call.Arguments[0].Position)
					}
				}
				require.True(t, found, "the original sink must remain available for bounded source evidence")
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
