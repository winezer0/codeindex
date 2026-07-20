package pipeline

import (
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/contracts"
	"github.com/winezer0/parser/basetypes"
)

// ContractInput 表示 resolver 契约解析所需上下文。
type ContractInput struct {
	Graph      graph_store.Store
	RepoPrefix string
	RootPath   string
}

// ResolveContracts 执行 resolver 阶段的契约匹配、包装器内联和路由前缀合并。
func ResolveContracts(input ContractInput) {
	if input.Graph == nil {
		return
	}
	reader := sourceReader{rootPath: input.RootPath}
	contracts.Resolve(input.Graph, contracts.Options{
		RepoPrefix:        input.RepoPrefix,
		ReadSourceForNode: reader.readSourceForNode,
		ReadSourceForPath: reader.readSourceForPath,
	})
}

type sourceReader struct {
	rootPath string
}

func (r sourceReader) readSourceForNode(n *basetypes.Node) ([]byte, bool) {
	if n == nil || n.FilePath == "" {
		return nil, false
	}
	data, err := os.ReadFile(r.resolveDiskPath(n.FilePath))
	if err != nil {
		return nil, false
	}
	return data, true
}

func (r sourceReader) readSourceForPath(filePath string) []byte {
	data, err := os.ReadFile(r.resolveDiskPath(filePath))
	if err != nil {
		return nil
	}
	return data
}

func (r sourceReader) resolveDiskPath(filePath string) string {
	if r.rootPath == "" {
		return filePath
	}
	return filepath.Join(r.rootPath, filePath)
}
