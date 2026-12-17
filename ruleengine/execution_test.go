package ruleengine

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
)

type countingReadSessionSource struct {
	graph_store.ContextReadSessionProvider
	calls atomic.Int32
}

func (source *countingReadSessionSource) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	source.calls.Add(1)
	return source.ContextReadSessionProvider.WithContextReadSession(ctx, fn)
}

func TestScanConcurrentNativeRulesPreservesIndependentResults(t *testing.T) {
	for _, workers := range []int{0, 1, 3, 20} {
		t.Run(strconv.Itoa(workers), func(t *testing.T) {
			original, root, graph := scanSessionGraph(t, true)
			require.NoError(t, original.Close())
			source := &countingReadSessionSource{ContextReadSessionProvider: graph}
			owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: source})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, owner.Close()) })
			current := validRule(rule.LocateNode, rule.ModeCF)
			current.Sources = []string{"Source"}
			result := Scan(t.Context(), Request{Session: owner, Workers: workers, Policy: &FlowPolicy{CallDepth: 8}, Code: codematch.Request{Root: root, Rules: []*rule.Rule{current, current, validRule(rule.LocateCode, rule.ModeNone)}}})
			require.Len(t, result.Rules, 3)
			for _, item := range result.Rules {
				require.NoError(t, item.Error)
				require.False(t, item.Incomplete)
				require.Len(t, item.Findings, 1)
			}
			require.Equal(t, 1, result.TextDiagnostics.ScannedFiles)
			require.Equal(t, "Source -> Sink (1 hops)", result.Rules[0].Findings[0].Message)
			wantLeases := int32(1)
			if workers > 1 {
				wantLeases = 2
			}
			require.Equal(t, wantLeases, source.calls.Load(), "concurrent graph rules should share one read snapshot per worker")
		})
	}
}
