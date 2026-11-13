package workspace

import (
	"context"
	"errors"
)

// ErrWorkspaceClosed rejects work after shutdown has started.
var ErrWorkspaceClosed = errors.New("workspace is shutting down")

// Shutdown stops task admission, cancels preparation, and releases the index after
// all tasks and borrowed query leases finish. Cleanup continues after a timeout;
// another call can wait for the same cleanup result.
func (s *State) Shutdown(ctx context.Context) error {
	s.taskMu.Lock()
	if s.shutdownDone == nil {
		s.shutdownDone = make(chan struct{})
		s.closing.Store(true)
		ids := make([]string, 0, len(s.tasks))
		for id := range s.tasks {
			ids = append(ids, id)
		}
		go s.finishShutdown(ids)
	}
	done := s.shutdownDone
	s.taskMu.Unlock()
	select {
	case <-done:
		return s.shutdownErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *State) finishShutdown(ids []string) {
	for _, id := range ids {
		s.CancelProjectTask(id)
	}
	s.taskWorkers.Wait()
	s.mu.Lock()
	prepared := s.prepared
	s.prepared = nil
	s.root, s.dbPath = "", ""
	s.includeTestFiles = false
	s.mu.Unlock()
	s.shutdownErr = closeWorkspaceIndex(prepared)
	close(s.shutdownDone)
}
