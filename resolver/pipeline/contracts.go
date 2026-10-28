package pipeline

import (
	"context"
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/contracts"
	"github.com/winezer0/codeindex/resolver/contracts/matching"
	"github.com/winezer0/parser/basetypes"
)

// ContractInput represents the context required for resolver contract resolution.
type ContractInput struct {
	Context    context.Context
	Graph      graph_store.ContextGraphWriter
	RepoPrefix string
	RootPath   string
}

// ResolveContracts executes contract matching, wrapper inlining, and route prefix joining during the resolver phase.
func ResolveContracts(input ContractInput) (matching.MatchResult, error) {
	if input.Graph == nil {
		return matching.MatchResult{}, nil
	}
	reader := sourceReader{rootPath: input.RootPath}
	ctx := input.Context
	if ctx == nil {
		return matching.MatchResult{}, graph_store.ErrNilContext
	}
	coordinator, ok := input.Graph.(graph_store.ContextResolutionCoordinator)
	if !ok {
		return matching.MatchResult{}, graph_store.ErrContextReaderUnavailable
	}
	release, err := coordinator.AcquireResolution(ctx)
	if err != nil {
		return matching.MatchResult{}, err
	}
	defer release()
	result, err := contracts.Resolve(input.Graph, contracts.Options{
		Context:           ctx,
		RepoPrefix:        input.RepoPrefix,
		ReadSourceForNode: reader.readSourceForNode,
		ReadSourceForPath: reader.readSourceForPath,
	})
	if err != nil {
		return result, err
	}
	return result, contracts.CanonicalizeRoutes(ctx, input.Graph)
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
