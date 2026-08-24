package indexer

import (
	"github.com/winezer0/codeindex/precontext"
	"go.uber.org/zap"
)

// Phase0PreScan scans the repository root directory and prepares the precontext needed by the parser context.
func (idx *Indexer) Phase0PreScan(absRoot string) {
	if absRoot == "" {
		return
	}
	layout := precontext.ScanLayout(precontext.ScanInput{
		RootPath:        absRoot,
		RepoPrefix:      idx.repoPrefix,
		WorkspaceID:     idx.workspaceID,
		ExcludePatterns: append([]string(nil), idx.config.ExcludePatterns...),
		ExcludeTests:    idx.config.ExcludeTests,
	})
	if idx.logger != nil {
		for _, err := range layout.Errors {
			idx.logger.Warn("precontext scan failed", zap.Error(err))
		}
	}
	if len(layout.Repos) == 0 {
		return
	}
	idx.prectx = layout.Repos[0]
	idx.rootPath = idx.prectx.Repo.RootPath
	idx.repoPrefix = idx.prectx.Repo.RepoPrefix
	idx.workspaceID = idx.prectx.Repo.WorkspaceID
}
