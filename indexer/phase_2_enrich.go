package indexer

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/enrich"
	moduleenrich "github.com/winezer0/codeindex/enrich/modulelink"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/graphboundary"
	"github.com/winezer0/codeindex/indexer/internal/identity"
	"github.com/winezer0/codeindex/indexer/internal/importgraph"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/parser/basetypes"
)

// Phase2EnrichGraph performs deterministic graph enhancement without resolving UNRS semantic placeholders.
func (idx *Indexer) Phase2EnrichGraph(ctx context.Context) error {
	if idx == nil || idx.graph == nil {
		return nil
	}
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	coordinator, ok := idx.graph.(graph_store.ContextResolutionCoordinator)
	if !ok {
		return nil
	}
	release, err := coordinator.AcquireResolution(ctx)
	if err != nil {
		return fmt.Errorf("acquire enrichment lock: %w", err)
	}
	defer release()
	graph := graphboundary.NewScopedWriter(idx.graph, idx.prectx.Repo.RepoPrefix, idx.prectx.Repo.WorkspaceID)
	manifestSpecs := make([]moduleenrich.ManifestSpecGroup, 0)
	if idx.prectx.ModuleIndex != nil {
		for _, module := range idx.prectx.ModuleIndex.ModulesForProject(".") {
			pc, err := idx.buildParserContext(module.ManifestPath, module.Ecosystem)
			if err != nil {
				return fmt.Errorf("build manifest classification context: %w", err)
			}
			manifestSpecs = append(manifestSpecs, moduleenrich.ManifestSpecGroup{
				FilePath:      module.ManifestPath,
				Specs:         module.Dependencies,
				ParserContext: pc,
			})
		}
	}
	if _, err := enrich.Run(enrich.Input{
		Context:                ctx,
		Graph:                  graph,
		ManifestSpecs:          manifestSpecs,
		Workspace:              idx.prectx.Workspace,
		Members:                idx.prectx.Members,
		PackageIndex:           idx.prectx.PackageIndex,
		TSAliasCache:           idx.prectx.TSAliasCache,
		RepoPrefix:             idx.prectx.Repo.RepoPrefix,
		RootPath:               idx.prectx.Repo.RootPath,
		Logger:                 idx.logger,
		ClassifyDiscoveredFile: identity.ClassifyDiscoveredFile,
	}); err != nil {
		return fmt.Errorf("graph enrichment: %w", err)
	}
	scopes, err := incrementalScopes(ctx, idx)
	if err != nil {
		return fmt.Errorf("collect import binding scopes: %w", err)
	}
	if err := importgraph.PersistImportBindingTargetUnits(ctx, importgraph.TargetUnitOptions{
		Graph: idx.graph, Scopes: scopes, TSAliasCache: idx.prectx.TSAliasCache,
		RepoPrefix: idx.prectx.Repo.RepoPrefix, RootPath: idx.prectx.Repo.RootPath,
		BuildParserContext: idx.buildParserContext,
	}); err != nil {
		return fmt.Errorf("persist import binding target units: %w", err)
	}
	if err := idx.projectModuleBindingDependencies(ctx, graph, manifestSpecs); err != nil {
		return fmt.Errorf("project module binding dependencies: %w", err)
	}
	return nil
}

func (idx *Indexer) projectModuleBindingDependencies(ctx context.Context, writer graph_store.MutationWriter, groups []moduleenrich.ManifestSpecGroup) error {
	scopes, err := incrementalScopes(ctx, idx)
	if err != nil {
		return err
	}
	specs := make([]manifest.Spec, 0)
	for _, group := range groups {
		specs = append(specs, group.Specs...)
	}
	ownModulePath := ""
	if idx.prectx.PackageIndex != nil {
		ownModulePath = idx.prectx.PackageIndex.ModulePath()
	}
	var desired, current []*basetypes.Edge
	read := func(snapshot graph_store.ContextReader) error {
		bindingReader, ok := snapshot.(graph_store.ScopedImportBindingSnapshotReader)
		if !ok {
			return graph_store.ErrContextReaderUnavailable
		}
		dependencyReader, ok := snapshot.(moduleenrich.BindingDependencyReader)
		if !ok {
			return graph_store.ErrContextReaderUnavailable
		}
		edgeReader, ok := snapshot.(graph_store.ContextEdgeQueryReader)
		if !ok {
			return graph_store.ErrContextReaderUnavailable
		}
		bindings := make([]graph_store.ImportBinding, 0)
		for _, codeScope := range scopes {
			items, readErr := bindingReader.ListAllImportBindingsInScopeContext(ctx, codeScope)
			if readErr != nil {
				return readErr
			}
			bindings = append(bindings, items...)
			edges, readErr := edgeReader.QueryEdgesContext(ctx, graph_store.EdgeQuery{Kinds: []basetypes.EdgeKind{basetypes.EdgeDependsOnModule}, WorkspaceIDs: []string{codeScope.WorkspaceID}, RepoPrefixes: []string{codeScope.RepoPrefix}, ProjectIDs: []string{codeScope.ProjectID}, ScopeIDs: []string{codeScope.ScopeID}})
			if readErr != nil {
				return readErr
			}
			current = append(current, edges...)
		}
		var buildErr error
		desired, buildErr = moduleenrich.BuildBindingDependencies(moduleenrich.BindingDependencyInput{Context: ctx, Graph: dependencyReader, Bindings: bindings, Specs: specs, OwnModulePath: ownModulePath})
		return buildErr
	}
	if provider, ok := idx.graph.(graph_store.ContextReadSessionProvider); ok {
		err = provider.WithContextReadSession(ctx, read)
	} else {
		err = read(idx.graph)
	}
	if err != nil {
		return err
	}
	_, err = moduleenrich.ReconcileBindingDependencies(ctx, writer, current, desired)
	return err
}
