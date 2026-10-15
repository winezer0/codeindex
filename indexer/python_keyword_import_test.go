package indexer_test

import (
	"fmt"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"slices"
	"testing"
)

// assertPythonImportedKeywords checks cross-file keyword targets and complex argument sources.
func assertPythonImportedKeywords(t *testing.T, store graph_store.Store, full bool) {
	t.Helper()
	var args, calls []string
	for _, e := range graph_testutil.AllEdges(t, t.Context(), store) {
		if e.SourceFile != "keyword_client.py" || (e.Kind != basetypes.EdgeCalls && e.Kind != basetypes.EdgeArgOf) {
			continue
		}
		to := basetypes.ToNodeFromID(e.To)
		if !to.IsResolved || to.FilePath != "keyword_api.py" || e.SourceCol != 5 {
			t.Errorf("wrong target/position: %+v", e)
		}
		if e.Kind == basetypes.EdgeCalls {
			calls = append(calls, fmt.Sprintf("%d:%s", e.Line, to.Name))
			continue
		}
		if fmt.Sprint(e.Meta[basetypes.MetaArgIndex]) != "0" || basetypes.ToNodeFromID(fmt.Sprint(e.Meta[basetypes.MetaCallerCallable])).Name != "run_imported" {
			t.Errorf("wrong slot/owner: %+v", e)
		}
		args = append(args, fmt.Sprintf("%d:%s:%s", e.Line, basetypes.ToNodeFromID(e.From).Name, to.Name))
	}
	want := []string{"3:x:required", "4:x:required", "4:y:optional", "6:x:required", "6:extra:accept_keywords"}
	if full {
		want = append(want, "5:x:required", "5:y:required")
	}
	for label, pair := range map[string][2][]string{"args": {args, want}, "calls": {calls, {"3:accept_keywords", "4:accept_keywords", "5:accept_keywords", "6:accept_keywords"}}} {
		slices.Sort(pair[0])
		slices.Sort(pair[1])
		if !slices.Equal(pair[0], pair[1]) {
			t.Errorf("%s=%v want=%v", label, pair[0], pair[1])
		}
	}
}
