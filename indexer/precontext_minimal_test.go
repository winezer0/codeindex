package indexer

import (
	"github.com/winezer0/codeindex/precontext"
	"testing"
)

func useMinimalPrecontext(t *testing.T, idx *Indexer) {
	t.Helper()
	idx.prectx = &precontext.Context{Repo: precontext.RepoContext{
		RootPath:    t.TempDir(),
		RepoPrefix:  idx.repoPrefix,
		WorkspaceID: idx.workspaceID,
	}}
}
