package indexer

import (
	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/di"
	"github.com/winezer0/codeindex/contracts2/envvar"
	"github.com/winezer0/codeindex/contracts2/gomod"
	"github.com/winezer0/codeindex/contracts2/graphql"
	"github.com/winezer0/codeindex/contracts2/grpc"
	"github.com/winezer0/codeindex/contracts2/http"
	"github.com/winezer0/codeindex/contracts2/thrift"
	"github.com/winezer0/codeindex/contracts2/topics"
	"github.com/winezer0/codeindex/contracts2/websocket"
	"github.com/winezer0/parser/basetypes"
)

// extractContracts runs the HTTP and gRPC contract extractors over a single
// file's parse result and returns any detected contracts.
func (idx *Indexer) extractContracts(
	filePath string,
	src []byte,
	nodes []*basetypes.Node,
	edges []*basetypes.Edge,
	tree basetypes.ParseTreeHandle,
) []contracts2.Contract {
	if idx.contractRegistry == nil {
		return nil
	}

	var all []contracts2.Contract

	// HTTP extractor
	httpExt := &http.HTTPExtractor{
		ClientAliases: idx.config.HTTPClientAliases,
	}
	if tree != nil {
		all = append(all, httpExt.ExtractWithTree(filePath, src, nodes, edges, tree)...)
	} else {
		all = append(all, httpExt.Extract(filePath, src, nodes, edges)...)
	}

	// gRPC extractor
	grpcExt := &grpc.GRPCExtractor{}
	all = append(all, grpcExt.Extract(filePath, src, nodes, edges)...)

	// Thrift extractor
	thriftExt := &thrift.ThriftExtractor{}
	all = append(all, thriftExt.Extract(filePath, src, nodes, edges)...)

	// GraphQL extractor
	graphqlExt := &graphql.GraphQLExtractor{}
	all = append(all, graphqlExt.Extract(filePath, src, nodes, edges)...)

	// Topic extractor
	topicExt := &topics.TopicExtractor{}
	all = append(all, topicExt.Extract(filePath, src, nodes, edges)...)

	// WebSocket extractor
	wsExt := &websocket.WebSocketExtractor{}
	all = append(all, wsExt.Extract(filePath, src, nodes, edges)...)

	// EnvVar extractor
	envExt := &envvar.EnvVarExtractor{}
	all = append(all, envExt.Extract(filePath, src, nodes, edges)...)

	// GoMod extractor
	gomodExt := &gomod.GoModExtractor{}
	all = append(all, gomodExt.Extract(filePath, src, nodes, edges)...)

	// DI extractor (NestJS microservice patterns)
	diExt := &di.DIExtractor{}
	all = append(all, diExt.Extract(filePath, src, nodes, edges)...)

	return all
}

// commitContracts writes detected contracts to the graph (as KindContract
// nodes + EdgeConsumes/EdgeProvides edges) and indexes them into the
// contract registry.
func (idx *Indexer) commitContracts(fileContracts []contracts2.Contract) {
	idx.contractCacheMu.Lock()
	defer idx.contractCacheMu.Unlock()

	for _, c := range fileContracts {
		// Deduplicate per-file: skip if already in the in-memory cache.
		cacheKey := c.ID + "::" + c.SymbolID
		if idx.contractCache == nil {
			idx.contractCache = make(map[string]*contractCacheEntry)
		}
		if _, exists := idx.contractCache[cacheKey]; exists {
			continue
		}
		idx.contractCache[cacheKey] = &contractCacheEntry{contract: c}

		// Write to graph
		commitContractToGraph(idx.graph, c)

		// Write to registry
		idx.contractRegistry.Add(c)
	}
}

// contractCacheEntry stores a contract so we don't re-insert it during
// a single indexing run.
type contractCacheEntry struct {
	contract contracts2.Contract
}

// commitContractToGraph creates a KindContract node and an edge from the
// associated symbol node to the contract node.
func commitContractToGraph(g graphStore, c contracts2.Contract) {
	if g == nil {
		return
	}

	// Upsert the contract node (idempotent by ID).
	if g.GetNode(c.ID) == nil {
		g.AddNode(&basetypes.Node{
			ID:          c.ID,
			Kind:        basetypes.KindContract,
			Name:        c.ID,
			FilePath:    c.FilePath,
			Language:    "contract",
			RepoPrefix:  c.RepoPrefix,
			WorkspaceID: c.EffectiveWorkspace(),
			ProjectID:   c.EffectiveProject(),
			Meta: map[string]any{
				"type":          string(c.Type),
				"role":          string(c.Role),
				"symbol_id":     c.SymbolID,
				"line":          c.Line,
				"confidence":    c.Confidence,
				"contract_meta": c.Meta,
			},
		})
	}

	// Skip edge creation if the contract has no associated symbol.
	if c.SymbolID == "" {
		return
	}

	// Check if edge already exists.
	for _, existing := range g.GetOutEdges(c.SymbolID) {
		if existing.Kind == basetypes.EdgeConsumes && existing.To == c.ID {
			return
		}
	}

	// Determine edge kind based on contract role.
	edgeKind := basetypes.EdgeConsumes
	if c.Role == contracts2.RoleProvider {
		edgeKind = basetypes.EdgeProvides
	}

	g.AddEdge(&basetypes.Edge{
		From:       c.SymbolID,
		To:         c.ID,
		Kind:       edgeKind,
		SourceFile: c.FilePath,
		Line:       c.Line,
	})
}

// graphStore is the minimal graph interface needed for contract commit.
type graphStore interface {
	AddNode(n *basetypes.Node)
	AddEdge(e *basetypes.Edge)
	GetNode(id string) *basetypes.Node
	GetOutEdges(nodeID string) []*basetypes.Edge
}
