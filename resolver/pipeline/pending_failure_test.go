package pipeline

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

type failingPendingStore struct {
	PendingDataflowStore
	cancel context.CancelFunc
	err    error
	calls  int
}

// HasPending enters the real pending pass after the initial resolver pass.
func (*failingPendingStore) HasPending() bool { return true }

// Process injects storage failure or cancellation at the callback boundary.
func (s *failingPendingStore) Process(_ context.Context, batch int, process PendingDataflowProcessor) (int, error) {
	s.calls++
	if s.cancel != nil {
		s.cancel()
		_, resolved, err := process([]basetypes.DataflowFact{{}})
		return resolved, err
	}
	return 0, s.err
}

// TestPendingFailureReleasesResolutionGate permits subsequent work after a mid-pipeline failure.
func TestPendingFailureReleasesResolutionGate(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(map[bool]string{false: "storage error", true: "callback cancellation"}[cancelled], func(t *testing.T) {
			graph := graph_memory.New()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := errors.New("pending storage failed")
			pending := &failingPendingStore{err: want}
			if cancelled {
				pending.cancel = cancel
				want = context.Canceled
			}
			result, err := Run(Input{Context: ctx, Graph: graph, PendingDataflow: pending})
			require.ErrorIs(t, err, want)
			require.Equal(t, 1, pending.calls)
			leaseCtx, leaseCancel := context.WithTimeout(t.Context(), time.Second)
			defer leaseCancel()
			release, err := graph.AcquireResolution(leaseCtx)
			require.NoError(t, err)
			release()
			_, err = Run(Input{Context: t.Context(), Graph: graph, Resolver: result.Resolver})
			require.NoError(t, err)
		})
	}
}
