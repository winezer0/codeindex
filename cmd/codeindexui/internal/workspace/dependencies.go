// Package workspace owns the web workbench's project and task lifecycles.
package workspace

import (
	"context"
	"log/slog"

	codequery "github.com/winezer0/codeindex/tools/queryserv"

	graphapp "github.com/winezer0/codeindex/projectindex"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
)

// ProjectIndexService prepares a project using the injected indexing lifecycle.
type ProjectIndexService interface {
	PrepareProject(context.Context, graphapp.ProjectRequest) (graphapp.ProjectResult, error)
}

// Connection identifies the resources owned by one opened project.
type Connection struct {
	Root             string
	DBPath           string
	Index            *graphapp.PreparedIndex
	IncludeTestFiles bool
}

// Dependencies contains lifecycle ports and an optional already prepared connection.
// Initial transfers ownership of an existing connection without creating another query session.
type Dependencies struct {
	ProjectIndexes     ProjectIndexService
	GraphIndexes       graphapp.Loader
	Logger             *slog.Logger
	Initial            Connection
	BeforeIndexPublish func()
	PublicError        func(string) string
}

// ProjectView contains project metadata without access to the resource owner.
// Report and preparation are borrowed only for the duration of a query callback.
type ProjectView struct {
	Open             bool
	Root             string
	DBPath           string
	Ready            bool
	IncludeTestFiles bool
	Preparation      *graphdomain.PreparationDiagnostics
}

// Metadata returns project identity without exposing the owned query session.
func (s *State) Metadata() ProjectView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	view := s.connectionLocked()
	view.Preparation = nil
	return view
}

func (s *State) connectionLocked() ProjectView {
	view := ProjectView{Root: s.root, DBPath: s.dbPath, IncludeTestFiles: s.includeTestFiles}
	if s.prepared != nil {
		view.Open = true
		view.Ready = s.prepared.Queries != nil
		view.Preparation = s.prepared.Preparation
	}
	return view
}

// Ready reports whether the current connection has a query owner.
func (s *State) Ready() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.prepared != nil && s.prepared.Queries != nil
}

// Logger returns the workspace's injected logger.
func (s *State) Logger() *slog.Logger { return s.logger }

// WithPreparedConnection snapshots metadata while borrowing the corresponding prepared index.
func (s *State) WithPreparedConnection(ctx context.Context, query func(*graphapp.PreparedIndex, ProjectView) error) error {
	return s.WithPreparedIndex(ctx, func(index *graphapp.PreparedIndex) error {
		return query(index, s.connectionLocked())
	})
}

// WithConnectionService keeps project metadata and native queries on the same owner.
// Callbacks use the supplied connection instead of recursively acquiring workspace locks.
func (s *State) WithConnectionService(ctx context.Context, query func(*codequery.Service, ProjectView) error) error {
	return s.WithPreparedIndex(ctx, func(index *graphapp.PreparedIndex) error {
		return index.Queries.WithService(ctx, func(service *codequery.Service) error {
			return query(service, s.connectionLocked())
		})
	})
}
