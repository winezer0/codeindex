package importlink

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type fileIndex struct {
	fileByPath  map[string]*basetypes.Node
	filesByBase map[string][]*basetypes.Node
	filesByStem map[string][]*basetypes.Node
	filesByDir  map[string][]*basetypes.Node
}

func buildFileIndex(ctx context.Context, g graph_store.ContextReader) (*fileIndex, error) {
	seq, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	nodes := slices.Collect(seq)
	return buildFileIndexFromNodes(nodes), nil
}
func buildFileIndexFromNodes(nodes []*basetypes.Node) *fileIndex {
	idx := &fileIndex{
		fileByPath:  make(map[string]*basetypes.Node),
		filesByBase: make(map[string][]*basetypes.Node),
		filesByStem: make(map[string][]*basetypes.Node),
		filesByDir:  make(map[string][]*basetypes.Node),
	}
	for _, node := range nodes {
		if node == nil || node.FilePath == "" {
			continue
		}
		path := canonicalFilePath(node.FilePath)
		idx.fileByPath[path] = node
		base := strings.ToLower(filepath.Base(path))
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		idx.filesByBase[base] = append(idx.filesByBase[base], node)
		idx.filesByStem[stem] = append(idx.filesByStem[stem], node)
		dir := canonicalFilePath(filepath.Dir(path))
		idx.filesByDir[dir] = append(idx.filesByDir[dir], node)
	}
	return idx
}
func (idx *fileIndex) inDir(path string) []*basetypes.Node {
	path = canonicalFilePath(path)
	var candidates []*basetypes.Node
	for dir, nodes := range idx.filesByDir {
		if dir == path || strings.HasPrefix(dir, path+"/") {
			candidates = append(candidates, nodes...)
		}
	}
	return candidates
}
func (idx *fileIndex) inLastDir(last string) []*basetypes.Node {
	var candidates []*basetypes.Node
	for dir, nodes := range idx.filesByDir {
		if lastPathComp(dir) == strings.ToLower(last) {
			candidates = append(candidates, nodes...)
		}
	}
	return candidates
}
func (idx *fileIndex) exact(path string) *basetypes.Node {
	for _, ext := range importProbeExts {
		probe := canonicalFilePath(path)
		if ext != "" && filepath.Ext(probe) == "" {
			probe += ext
		}
		if node := idx.fileByPath[probe]; node != nil {
			return node
		}
	}
	return nil
}
func (idx *fileIndex) uniqueByName(path string) (*basetypes.Node, []*basetypes.Node) {
	base := strings.ToLower(filepath.Base(canonicalFilePath(path)))
	candidates := idx.filesByBase[base]
	if filepath.Ext(base) == "" {
		candidates = idx.filesByStem[base]
	}
	if len(candidates) == 1 {
		return candidates[0], candidates
	}
	return nil, candidates
}
func canonicalFilePath(path string) string {
	return strings.ToLower(filepath.ToSlash(filepath.Clean(path)))
}
