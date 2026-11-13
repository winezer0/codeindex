package batch

import "context"

// Shutdown stops admission, cancels jobs, and waits for all workers to finish.
// A timed-out caller can retry without reopening admission.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	if m.shutdownDone == nil {
		m.shutdownDone = make(chan struct{})
		m.closed = true
		for _, current := range m.jobs {
			current.cancel()
		}
		go func() {
			m.running.Wait()
			close(m.shutdownDone)
		}()
	}
	done := m.shutdownDone
	m.mu.Unlock()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
