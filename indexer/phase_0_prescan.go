package indexer

import (
	"context"
	"log/slog"

	"github.com/winezer0/codeindex/precontext"
)

// Phase0PreScan scans the repository root directory and prepares the precontext needed by the parser context.
func (idx *Indexer) Phase0PreScan(absRoot string) {
	idx.Phase0PreScanContext(context.Background(), absRoot)
}

// Phase0PreScanContext scans the repository root while honoring cancellation.
func (idx *Indexer) Phase0PreScanContext(ctx context.Context, absRoot string) {
	idx.resetBuildIdentityProvider()
	if absRoot == "" {
		return
	}
	exclusionSpec := idx.config.ExclusionSpec()
	layout := precontext.ScanLayoutContext(ctx, precontext.ScanInput{
		RootPath:    absRoot,
		RepoPrefix:  idx.repoPrefix,
		WorkspaceID: idx.workspaceID,
		Exclusions:  &exclusionSpec,
	})
	if idx.logger != nil {
		for _, err := range layout.Errors {
			idx.logger.WarnContext(ctx, "precontext scan failed", slog.Any("error", err))
		}
	}
	if len(layout.Errors) > 0 {
		return
	}
	if len(layout.Repos) == 0 {
		return
	}
	idx.prectx = layout.Repos[0]
	idx.rootPath = idx.prectx.Repo.RootPath
	idx.repoPrefix = idx.prectx.Repo.RepoPrefix
	idx.workspaceID = idx.prectx.Repo.WorkspaceID
}
