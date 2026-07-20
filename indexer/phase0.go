package indexer

import (
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/packageindex"
	"github.com/winezer0/codeindex/precontext/projectindex"
	"github.com/winezer0/codeindex/precontext/workspace"
)

// Phase0PreScan 扫描仓库根目录并准备 parser context 所需的前置上下文。
func (idx *Indexer) Phase0PreScan(absRoot string) {
	if absRoot == "" {
		return
	}
	root := idx.effectiveAbsRoot(absRoot)
	if idx.rootPath == "" {
		idx.rootPath = root
	}

	// 1. Detect and parse all manifest files
	specs := manifest.ScanRoot(root)
	idx.moduleSpecs = specs

	// 2. Detect package manager workspace context for later graph enrichment.
	idx.moduleWorkspace = workspace.Detect(root)
	idx.moduleWorkspacePk = workspace.ResolveMembers(root, idx.moduleWorkspace)

	// 3. Pre-load TypeScript path alias collection into cache for later phases.
	//    This avoids re-scanning tsconfig.json files during edge resolution.
	if idx.tsalias != nil {
		idx.tsalias.LoadCollection(idx.repoPrefix, root)
	}

	// 4. Build project package name index for later import resolution.
	//    Maps logical package names to physical directory paths.
	if idx.packageIndex == nil {
		idx.packageIndex = packageindex.NewPackageIndex()
	}
	idx.packageIndex.ScanRepo(root)

	// 5. Build project boundary index once. Later phases query by path only.
	if idx.projectIndex == nil {
		idx.projectIndex = projectindex.New()
	}
	idx.projectIndex.ScanRepo(root)
}
