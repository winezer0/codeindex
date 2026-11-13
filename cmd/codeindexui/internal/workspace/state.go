package workspace

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/indexer"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// State owns one workbench connection and serializes project replacement.
type State struct {
	mu                 sync.RWMutex
	root               string
	dbPath             string
	prepared           *graphapp.PreparedIndex
	includeTestFiles   bool
	taskMu             sync.RWMutex
	tasks              map[string]*projectTask
	activeTask         string
	closing            atomic.Bool
	taskWorkers        sync.WaitGroup
	shutdownDone       chan struct{}
	shutdownErr        error
	logger             *slog.Logger
	projectIndexes     ProjectIndexService
	graphIndexes       graphapp.Loader
	beforeIndexPublish func()
	publicError        func(string) string
}

// OpenOptions describes an explicit project indexing operation.
type OpenOptions struct {
	Root             string
	Action           IndexAction
	IncludeTestFiles bool
	SemanticConfig   graphapp.SemanticConfig
	Progress         func(indexer.IndexProgress)
	task             *projectTask
}

type projectConnectionSnapshot struct {
	root             string
	dbPath           string
	includeTestFiles bool
}

// IndexAction selects the existing project preparation mode.
type IndexAction string

const (
	IndexActionLoad    IndexAction = "load"
	IndexActionAuto    IndexAction = "auto"
	IndexActionRebuild IndexAction = "rebuild"
)

// New creates a workspace using injected lifecycle ports.
func New(dependencies Dependencies) *State {
	return &State{
		tasks: make(map[string]*projectTask), logger: normalizeLogger(dependencies.Logger),
		projectIndexes: dependencies.ProjectIndexes, graphIndexes: dependencies.GraphIndexes,
		beforeIndexPublish: dependencies.BeforeIndexPublish, publicError: dependencies.PublicError,
		root: dependencies.Initial.Root, dbPath: dependencies.Initial.DBPath, prepared: dependencies.Initial.Index, includeTestFiles: dependencies.Initial.IncludeTestFiles,
	}
}

// Open opens or rebuilds a project using the existing indexing lifecycle.
func (s *State) Open(ctx context.Context, root string, rebuild, includeTestFiles bool) error {
	action := IndexActionLoad
	if rebuild {
		action = IndexActionRebuild
	}
	return s.OpenProject(ctx, OpenOptions{Root: root, Action: action, IncludeTestFiles: includeTestFiles}, nil)
}

// CloseProject detaches the active provider without deleting its index or recent-project record.
func (s *State) CloseProject() error {
	s.taskMu.Lock()
	defer s.taskMu.Unlock()
	if s.closing.Load() {
		return ErrWorkspaceClosed
	}
	if s.activeTask != "" {
		if task := s.tasks[s.activeTask]; task != nil {
			state := task.Snapshot().State
			if state == "queued" || state == "running" || state == "cancelling" {
				return ErrProjectTaskActive
			}
		}
	}

	s.mu.Lock()
	prepared := s.prepared
	s.root = ""
	s.dbPath = ""
	s.prepared = nil
	s.includeTestFiles = false
	s.mu.Unlock()
	if s.logger != nil {
		s.logger.Info("project connection closed")
	}
	return closeWorkspaceIndex(prepared)
}

// detachIndexForRebuild detaches readers before the same index path is rebuilt.
// same SQLite path for writing. Windows requires every reader handle to be
// released before the index file can be rebuilt.
func (s *State) detachIndexForRebuild(dbPath string) func() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dbPath != dbPath || s.prepared == nil {
		return nil
	}
	prepared := s.prepared
	s.prepared = nil
	return func() error { return closeWorkspaceIndex(prepared) }
}

// projectConnectionSnapshot captures an opaque connection checkpoint for cancellation recovery.
func (s *State) projectConnectionSnapshot(dbPath string) *projectConnectionSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.dbPath != dbPath || s.prepared == nil || s.root == "" {
		return nil
	}
	return &projectConnectionSnapshot{root: s.root, dbPath: s.dbPath, includeTestFiles: s.includeTestFiles}
}

// restoreProjectConnection reopens a checkpoint using the injected index preparer.
func (s *State) restoreProjectConnection(snapshot projectConnectionSnapshot) error {
	if s.graphIndexes == nil {
		return fmt.Errorf("restore previous code index: graph index service is unavailable")
	}
	restoreCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	prepared, err := s.graphIndexes.Load(restoreCtx, snapshot.root, snapshot.includeTestFiles)
	if err != nil {
		return fmt.Errorf("open previous code index: %w", err)
	}
	if prepared.Path != snapshot.dbPath {
		return prepared.Close(fmt.Errorf("restore previous code index: path mismatch"))
	}
	if prepared.Queries == nil {
		return prepared.Close(toolscontract.ErrCapabilityUnavailable)
	}
	s.mu.Lock()
	previousPrepared := s.prepared
	s.root, s.dbPath = snapshot.root, snapshot.dbPath
	s.prepared = prepared
	s.includeTestFiles = snapshot.includeTestFiles
	s.mu.Unlock()
	return closeWorkspaceIndex(previousPrepared)
}

// closeWorkspaceIndex releases only the prepared native resource owner.
func closeWorkspaceIndex(prepared *graphapp.PreparedIndex) error {
	return prepared.Close(nil)
}

// WithCodeIndexService borrows the active project query owner while preventing replacement.
func (s *State) WithCodeIndexService(ctx context.Context, query func(*codequery.Service) error) error {
	return s.WithPreparedIndex(ctx, func(index *graphapp.PreparedIndex) error {
		return index.Queries.WithService(ctx, query)
	})
}

// IndexIncludesTestFiles returns the active project indexing policy.
func (s *State) IndexIncludesTestFiles() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.includeTestFiles
}

// ActiveProjectRoot returns the currently opened project without exposing workspace state.
func (s *State) ActiveProjectRoot() (string, bool) {
	s.taskMu.RLock()
	if task := s.tasks[s.activeTask]; task != nil {
		state := task.Snapshot().State
		if state == "queued" || state == "running" || state == "cancelling" {
			s.taskMu.RUnlock()
			return "", false
		}
	}
	s.taskMu.RUnlock()
	view := s.Metadata()
	return view.Root, view.Root != "" && view.Ready
}
