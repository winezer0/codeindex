package indexer

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/parser/basetypes"
)

// IndexContext carries the canonical scope used while materializing indexed nodes.
type IndexContext struct {
	WorkspaceID           string
	RepoPrefix            string
	ProjectID             string
	ScopeID               string
	ProjectRoot           string
	BuildIdentityProvider buildidentity.Provider
}

// Validate checks the minimum identity required for a scoped node rewrite.
func (ctx IndexContext) Validate() error {
	if strings.TrimSpace(ctx.ProjectID) == "" {
		return fmt.Errorf("index context project ID is empty")
	}
	if strings.TrimSpace(ctx.ScopeID) == "" {
		return fmt.Errorf("index context scope ID is empty")
	}
	return nil
}

// ApplyNode assigns canonical scope fields and resolves code-unit metadata.
func (ctx IndexContext) ApplyNode(node *basetypes.Node) error {
	if node == nil {
		return fmt.Errorf("index context node is nil")
	}
	if err := ctx.Validate(); err != nil {
		return err
	}
	identity := buildidentity.Identity{}
	if ctx.BuildIdentityProvider != nil {
		resolved, err := ctx.BuildIdentityProvider.Resolve(buildidentity.Request{
			WorkspaceID: ctx.WorkspaceID, RepoPrefix: ctx.RepoPrefix, ProjectID: ctx.ProjectID, ProjectRoot: ctx.ProjectRoot,
			Language: node.Language, FilePath: node.FilePath,
		})
		if err != nil {
			return fmt.Errorf("resolve build identity: %w", err)
		}
		identity = resolved.Normalize()
	}
	node.WorkspaceID = ctx.WorkspaceID
	node.RepoPrefix = ctx.RepoPrefix
	node.ProjectID = ctx.ProjectID
	node.ScopeID = ctx.ScopeID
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
	return nil
}
