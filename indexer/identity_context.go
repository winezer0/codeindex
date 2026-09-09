package indexer

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/langutils/callable"
)

// IndexContext carries the canonical scope used while materializing indexed nodes.
type IndexContext struct {
	WorkspaceID           string
	RepoPrefix            string
	ProjectID             string
	ScopeID               string
	RepositoryRoot        string
	ProjectRoot           string
	BuildIdentityProvider buildidentity.Provider
}

// resetBuildIdentityProvider clears identities tied to an earlier Phase 0 snapshot.
func (idx *Indexer) resetBuildIdentityProvider() {
	if idx == nil {
		return
	}
	if resetter, ok := idx.config.BuildIdentityProvider.(buildidentity.CacheResetter); ok {
		resetter.Reset()
	}
}

// Validate checks the minimum identity required for a scoped node rewrite.
func (ctx IndexContext) Validate() error {
	if _, err := scope.BuildProjectIdentity(ctx.WorkspaceID, ctx.RepoPrefix, ctx.ProjectID); err != nil {
		return fmt.Errorf("index context project identity: %w", err)
	}
	expectedScope, err := scope.BuildScopeID(ctx.WorkspaceID, ctx.RepoPrefix, ctx.ProjectID)
	if err != nil {
		return fmt.Errorf("index context scope identity: %w", err)
	}
	if ctx.ScopeID != expectedScope {
		return fmt.Errorf("index context scope ID %q does not match %q", ctx.ScopeID, expectedScope)
	}
	return nil
}

// ApplyNode assigns canonical scope fields and resolves code-unit metadata.
func (ctx IndexContext) ApplyNode(node *basetypes.Node) error {
	_, err := ctx.ApplyNodeResolution(context.Background(), node)
	return err
}

// ApplyNodeResolution assigns scope fields and returns non-fatal identity diagnostics.
func (ctx IndexContext) ApplyNodeResolution(runCtx context.Context, node *basetypes.Node) (buildidentity.Resolution, error) {
	if node == nil {
		return buildidentity.Resolution{}, fmt.Errorf("index context node is nil")
	}
	if err := ctx.Validate(); err != nil {
		return buildidentity.Resolution{}, err
	}
	resolution := buildidentity.Resolution{}
	if ctx.BuildIdentityProvider != nil {
		resolved, err := ctx.BuildIdentityProvider.ResolveContext(runCtx, buildidentity.Request{
			WorkspaceID: ctx.WorkspaceID, RepoPrefix: ctx.RepoPrefix, ProjectID: ctx.ProjectID, RepositoryRoot: ctx.RepositoryRoot, ProjectRoot: ctx.ProjectRoot,
			Language: node.Language, FilePath: node.FilePath,
		})
		if err != nil {
			return buildidentity.Resolution{}, fmt.Errorf("resolve build identity: %w", err)
		}
		resolution = resolved.Normalize()
		if err := resolution.ValidateFor(buildidentity.Request{WorkspaceID: ctx.WorkspaceID, RepoPrefix: ctx.RepoPrefix, ProjectID: ctx.ProjectID}); err != nil {
			return buildidentity.Resolution{}, fmt.Errorf("resolve build identity: %w", err)
		}
	}
	node.WorkspaceID = ctx.WorkspaceID
	node.RepoPrefix = ctx.RepoPrefix
	node.ProjectID = ctx.ProjectID
	node.ScopeID = ctx.ScopeID
	identity := resolution.Identity
	if identity.AssemblyID != "" || identity.CompilationModuleID != "" {
		if node.Meta == nil {
			node.Meta = make(map[string]any)
		}
		if identity.AssemblyID != "" {
			node.Meta[basetypes.MetaAssemblyID] = identity.AssemblyID
		}
		if identity.CompilationModuleID != "" {
			node.Meta[basetypes.MetaCompilationID] = identity.CompilationModuleID
		}
	}
	applyCodeUnitIdentity(node)
	applyBuildIdentityGrants(node, resolution)
	return resolution, nil
}

func applyBuildIdentityGrants(node *basetypes.Node, resolution buildidentity.Resolution) {
	boundaries := callable.AccessBoundaries(node)
	for index := range boundaries {
		var identities []string
		switch boundaries[index].Scope {
		case basetypes.AccessScopeAssembly:
			identities = resolution.FriendAssemblyIDs
		case basetypes.AccessScopeCompilationModule:
			identities = resolution.FriendCompilationModuleIDs
		}
		for _, identity := range identities {
			boundaries[index].Grants = appendUniqueGrant(boundaries[index].Grants, basetypes.AccessGrant{Identity: identity, Origin: basetypes.AccessGrantOriginDeclaration})
		}
	}
	callable.SetAccessBoundaries(node, boundaries)
}
