// Package precontext 负责构建 parser 前置上下文。
package precontext

import (
	"path/filepath"

	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/packageindex"
	"github.com/winezer0/codeindex/precontext/projectindex"
	"github.com/winezer0/codeindex/precontext/repo"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/codeindex/precontext/workspace"
)

// RepoContext 表示单仓库索引运行单元的身份上下文。
type RepoContext struct {
	RootPath    string
	RepoPrefix  string
	WorkspaceID string
}

// Context 聚合 Phase0 生成的 parser 前置上下文。
type Context struct {
	Repo             RepoContext
	Manifests        []manifest.Spec
	Workspace        *workspace.WorkspaceManifest
	Members          []workspace.WorkspaceMember
	ExcludedRelRoots []string
	PackageIndex     *packageindex.PackageIndex
	ProjectIndex     *projectindex.Index
	TSAliasCache     *tsalias.Cache
	Errors           []error
}

// ScanInput 表示构建 Phase0 前置上下文所需的输入。
type ScanInput struct {
	RootPath     string
	RepoPrefix   string
	WorkspaceID  string
	PackageIndex *packageindex.PackageIndex
	ProjectIndex *projectindex.Index
	TSAliasCache *tsalias.Cache
}

// Scan 扫描仓库根目录并返回完整 Phase0 前置上下文。
func Scan(input ScanInput) *Context {
	root := effectiveRoot(input.RootPath)
	repoPrefix := input.RepoPrefix
	if root != "" && repoPrefix == "" {
		if detected, err := repo.DetectRepo(root); err == nil {
			repoPrefix = detected
		}
	}
	workspaceID := input.WorkspaceID
	if root != "" && workspaceID == "" {
		workspaceID = filepath.Base(root)
	}
	ctx := &Context{
		Repo: RepoContext{
			RootPath:    root,
			RepoPrefix:  repoPrefix,
			WorkspaceID: workspaceID,
		},
		PackageIndex: input.PackageIndex,
		ProjectIndex: input.ProjectIndex,
		TSAliasCache: input.TSAliasCache,
	}
	if root == "" {
		return ctx
	}

	ctx.Manifests = manifest.ScanRoot(root)
	ctx.Workspace = workspace.Detect(root)
	ctx.Members = workspace.ResolveMembers(root, ctx.Workspace)
	ctx.loadTSAlias(root)
	ctx.scanPackageIndex(root)
	ctx.scanProjectIndex(root)
	return ctx
}

func effectiveRoot(root string) string {
	if root == "" {
		return ""
	}
	if abs, err := filepath.Abs(root); err == nil {
		return abs
	}
	return root
}

func (ctx *Context) loadTSAlias(root string) {
	if ctx.TSAliasCache == nil {
		ctx.TSAliasCache = tsalias.New()
	}
	ctx.TSAliasCache.LoadCollection(ctx.Repo.RepoPrefix, root)
}

func (ctx *Context) scanPackageIndex(root string) {
	if ctx.PackageIndex == nil {
		ctx.PackageIndex = packageindex.NewPackageIndex()
	}
	if err := ctx.PackageIndex.ScanRepo(root); err != nil {
		ctx.Errors = append(ctx.Errors, err)
	}
}

func (ctx *Context) scanProjectIndex(root string) {
	if ctx.ProjectIndex == nil {
		ctx.ProjectIndex = projectindex.New()
	}
	if err := ctx.ProjectIndex.ScanRepo(root); err != nil {
		ctx.Errors = append(ctx.Errors, err)
	}
}
