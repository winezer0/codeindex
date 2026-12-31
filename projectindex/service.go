// Package projectindex owns project index preparation and query sessions.
package projectindex

import (
	"context"
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/analysiscontract"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
	"github.com/winezer0/codeindex/projectindex/indexpath"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	indexFileName           = indexpath.DefaultFileName
	preparedIndexCloseError = "graphindex: close query session: %w"
)

// Dependencies are infrastructure ports required by graph-index preparation.
type Dependencies struct {
	Open        func(context.Context, string) (codequery.PublicationBackend, error)
	PathArchive func(string) (codequery.PathArchive, error)
}

// Preparer creates or reuses a validated graph index.
type Preparer interface {
	Prepare(context.Context, string, bool) (*PreparedIndex, error)
}

// PrepareOptions contains source-selection settings and request-scoped progress observers.
type PrepareOptions struct {
	DataflowMode DataflowMode
	// FullValueFlowEnabled is retained for callers using the former two-state API.
	FullValueFlowEnabled      bool
	IncludeTestFiles          bool
	ExcludePatterns           []string
	OverrideBuiltinExclusions bool
	Progress                  func(string)
	IndexProgress             func(IndexProgress)
}

// PolicyPreparer prepares indexes using the complete source-selection policy.
type PolicyPreparer interface {
	PrepareWithOptions(context.Context, string, PrepareOptions) (*PreparedIndex, error)
}

// Loader opens published facts without generating or repairing persisted indexes.
type Loader interface {
	Load(context.Context, string, bool) (*PreparedIndex, error)
}

// PreparedIndex exposes one native read-only query owner and its published build capability.
type PreparedIndex struct {
	DataflowMode         DataflowMode
	BaseValueFlowEnabled bool
	FullValueFlowEnabled bool
	FullValueFlowStatus  string
	Queries              *codequery.Session
	Path                 string
	Action               graphdomain.Action
	Preparation          *graphdomain.PreparationDiagnostics
}

// DataflowCapabilities is the validated CodeIndex build capability contract.
type DataflowCapabilities = analysiscontract.DataflowCapabilities

// Close delegates parser and backend release to the public owner, preserving earlier failures.
func (index *PreparedIndex) Close(cause error) error {
	if index == nil || index.Queries == nil {
		return cause
	}
	if err := index.Queries.Close(); err != nil {
		return errors.Join(cause, fmt.Errorf(preparedIndexCloseError, err))
	}
	return cause
}

// Service implements graph-index preparation.
type Service struct {
	dependencies Dependencies
	projects     *ProjectService
}

// NewService creates a graph-index lifecycle service.
func NewService(dependencies Dependencies, projects *ProjectService) (*Service, error) {
	if dependencies.Open == nil || projects == nil {
		return nil, fmt.Errorf("graphindex: complete dependencies are required")
	}
	return &Service{dependencies: dependencies, projects: projects}, nil
}

// Prepare creates or reuses an index and returns its validated provider.
func (service *Service) Prepare(ctx context.Context, codeRoot string, includeTestFiles bool) (*PreparedIndex, error) {
	return service.PrepareWithOptions(ctx, codeRoot, PrepareOptions{IncludeTestFiles: includeTestFiles})
}

// PrepareWithOptions creates or reuses an index for the supplied source-selection policy.
func (service *Service) PrepareWithOptions(ctx context.Context, codeRoot string, options PrepareOptions) (*PreparedIndex, error) {
	return service.prepare(ctx, codeRoot, options, ProjectModeEnsure)
}

// Load opens a validated existing index without generating or updating persisted facts.
func (service *Service) Load(ctx context.Context, codeRoot string, includeTestFiles bool) (*PreparedIndex, error) {
	return service.prepare(ctx, codeRoot, PrepareOptions{IncludeTestFiles: includeTestFiles}, ProjectModeLoad)
}

// CreateMissing creates an absent index and otherwise loads existing facts without repair or updates.
func (service *Service) CreateMissing(ctx context.Context, codeRoot string, includeTestFiles bool) (*PreparedIndex, error) {
	return service.prepare(ctx, codeRoot, PrepareOptions{IncludeTestFiles: includeTestFiles}, ProjectModeCreateMissing)
}

// CreateMissingWithOptions creates only the policy-specific missing index.
func (service *Service) CreateMissingWithOptions(ctx context.Context, codeRoot string, options PrepareOptions) (*PreparedIndex, error) {
	return service.prepare(ctx, codeRoot, options, ProjectModeCreateMissing)
}

// prepare selects the lifecycle mode before acquiring one native query owner.
func (service *Service) prepare(ctx context.Context, codeRoot string, options PrepareOptions, mode ProjectMode) (*PreparedIndex, error) {
	if service == nil {
		return nil, fmt.Errorf("graphindex: service is required")
	}
	if codeRoot == "" {
		return nil, fmt.Errorf("graphindex: code root is required")
	}
	project, err := service.projects.PrepareProject(ctx, ProjectRequest{
		InputPath: codeRoot, Mode: mode, IncludeTestFiles: options.IncludeTestFiles,
		DataflowMode: options.DataflowMode, FullValueFlowEnabled: options.FullValueFlowEnabled,
		Progress: options.Progress, IndexProgress: options.IndexProgress,
		ExcludePatterns: append([]string(nil), options.ExcludePatterns...), OverrideBuiltinExclusions: options.OverrideBuiltinExclusions,
		// Go value-flow edges are produced by the analyzer/fallback providers.
		// Keep them enabled for the production graph; an empty config would
		// otherwise overwrite codeindex's defaults and silently disable them.
		SemanticConfig: SemanticConfig{
			EnableGoAnalysis:             true,
			EnableStdlibCallableFallback: true,
		},
	})
	if err != nil {
		return nil, err
	}
	path, action := project.Path, project.Action
	codeRoot = project.Root
	provider, err := service.dependencies.Open(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("graphindex: open %s: %w", path, err)
	}
	if provider == nil {
		return nil, fmt.Errorf("graphindex: open %s returned a nil backend", path)
	}
	source, err := codequery.NewPublishSource(provider)
	if err != nil {
		return nil, errors.Join(err, provider.Close())
	}
	var archive codequery.PathArchive
	if service.dependencies.PathArchive != nil {
		archive, err = service.dependencies.PathArchive(path)
		if err != nil {
			return nil, errors.Join(err, source.Close())
		}
	}
	queries, err := codequery.NewSession(codequery.SessionConfig{Root: codeRoot, Source: source, Closer: source, PathArchive: archive})
	if err != nil {
		return nil, errors.Join(err, source.Close())
	}
	prepared := &PreparedIndex{
		DataflowMode:         project.DataflowMode,
		BaseValueFlowEnabled: project.BaseValueFlowEnabled,
		FullValueFlowEnabled: project.FullValueFlowEnabled,
		FullValueFlowStatus:  project.FullValueFlowStatus,
		Queries:              queries,
		Path:                 path,
		Action:               action,
		Preparation:          project.Preparation,
	}
	var nodes toolscontract.NodeCatalogResult
	err = queries.WithService(ctx, func(service *codequery.Service) error {
		var err error
		nodes, err = service.QueryNodes(ctx, toolscontract.NodeCatalogRequest{CatalogPage: toolscontract.CatalogPage{Limit: 1}})
		return err
	})
	if err != nil {
		return nil, prepared.Close(fmt.Errorf("graphindex: validate %s: %w", path, err))
	}
	if len(nodes.Nodes) == 0 {
		return nil, prepared.Close(fmt.Errorf("graphindex: index contains no nodes: %s", path))
	}
	return prepared, nil
}

var _ Preparer = (*Service)(nil)
var _ PolicyPreparer = (*Service)(nil)
var _ Loader = (*Service)(nil)
