package indexer

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// persistIndexMetadata stores the completed index's stable graph counts and file-time ledger.
func (idx *Indexer) persistIndexMetadata(files []walkedFile) error {
	if writer, ok := idx.graph.(graph_store.FileMtimeReplacer); ok {
		mtimes := make(map[string]int64, len(files))
		for _, file := range files {
			rel, err := filepath.Rel(idx.rootPath, file.path)
			if err != nil {
				return fmt.Errorf("index metadata relative path: %w", err)
			}
			mtimes[filepath.ToSlash(rel)] = file.mtimeNano
		}
		if err := writer.ReplaceFileMtimes(idx.repoPrefix, mtimes); err != nil {
			return fmt.Errorf("replace file mtimes: %w", err)
		}
	}
	writer, ok := idx.graph.(graph_store.RepoIndexStateWriter)
	if !ok {
		return nil
	}
	stats := idx.graph.Stats()
	state := graph_store.RepoIndexState{
		RepoPrefix:        idx.repoPrefix,
		IndexedAt:         time.Now().UTC().Unix(),
		NodeCount:         stats.TotalNodes,
		EdgeCount:         stats.TotalEdges,
		ExtractorVersions: contextContractSnapshot(),
	}
	if err := writer.SetRepoIndexState(state); err != nil {
		return fmt.Errorf("set repo index state: %w", err)
	}
	return nil
}
