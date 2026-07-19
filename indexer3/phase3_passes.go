package indexer3

import (
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/contracts3/resolve"
	"github.com/winezer0/parser/basetypes"
)

// Phase3GraphPasses runs graph-wide derivation passes after edge resolution.
// This phase reads from and writes to the graph — contracts matching,
// wrapper inlining, and route prefix joining.
func (idx *Indexer3) Phase3GraphPasses() {
	if !idx.config.EnableContracts {
		return
	}
	resolve.Resolve(idx.graph, resolve.Options{
		RepoPrefix:        idx.repoPrefix,
		ReadSourceForNode: idx.readSourceForNode,
		ReadSourceForPath: idx.readSourceForPath,
	})
}

// readSourceForNode reads the source file corresponding to a graph node from disk.
func (idx *Indexer3) readSourceForNode(n *basetypes.Node) ([]byte, bool) {
	if n == nil || n.FilePath == "" {
		return nil, false
	}
	diskPath := idx.resolveDiskPath(n.FilePath)
	data, err := os.ReadFile(diskPath)
	if err != nil {
		return nil, false
	}
	return data, true
}

// readSourceForPath reads source file content from disk for the given path.
func (idx *Indexer3) readSourceForPath(filePath string) []byte {
	diskPath := idx.resolveDiskPath(filePath)
	data, _ := os.ReadFile(diskPath)
	return data
}

// scanFilePaths returns all indexed file paths from the graph.
func (idx *Indexer3) scanFilePaths() []string {
	nodes := idx.graph.GetRepoNodes(idx.repoPrefix)
	seen := make(map[string]struct{})
	var paths []string
	for _, n := range nodes {
		if n == nil || n.FilePath == "" {
			continue
		}
		if _, ok := seen[n.FilePath]; ok {
			continue
		}
		seen[n.FilePath] = struct{}{}
		paths = append(paths, n.FilePath)
	}
	return paths
}

// resolveDiskPath converts a logical path to a physical disk path.
func (idx *Indexer3) resolveDiskPath(filePath string) string {
	if idx.rootPath == "" {
		return filePath
	}
	return filepath.Join(idx.rootPath, filePath)
}
