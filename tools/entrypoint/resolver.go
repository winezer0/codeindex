package entrypoint

import (
	"context"
	"slices"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const defaultScanBudget = 5000

var entrypointCallableNodeKinds = []basetypes.NodeKind{
	basetypes.KindFunction,
	basetypes.KindMethod,
	basetypes.KindClosure,
}

var entrypointNodeKinds = append(append([]basetypes.NodeKind(nil), entrypointCallableNodeKinds...), basetypes.KindFile)

// Resolver derives entrypoint findings from graph facts without mutating the graph.
type Resolver struct {
	store graph_store.ContextReader
}

// NewResolver creates an entrypoint resolver backed by the supplied graph store.
func NewResolver(store graph_store.ContextReader) *Resolver {
	return &Resolver{store: store}
}

// Resolve returns entrypoint findings, the number of scanned nodes, and scan truncation.
func (r *Resolver) Resolve(ctx context.Context, req toolscontract.FindEntrypointsRequest) ([]toolscontract.EntrypointFinding, int, bool, error) {
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	budget := positiveOrDefault(req.ScanBudget, defaultScanBudget)
	kinds := entrypointCallableNodeKinds
	if req.IncludeModules {
		kinds = entrypointNodeKinds
	}
	scannedNodes, scanTruncated, err := readScopedNodesLimited(ctx, r.store, kinds, filter, budget)
	if err != nil {
		return nil, 0, false, err
	}

	provideSeq, err := graph_store.ReadEdgesByKindStrict(ctx, r.store, basetypes.EdgeProvides)
	if err != nil {
		return nil, 0, false, wrapBackendError("entrypoint_provides", err)
	}
	provides := slices.Collect(provideSeq)
	annotatedSeq, err := graph_store.ReadEdgesByKindStrict(ctx, r.store, basetypes.EdgeAnnotated)
	if err != nil {
		return nil, 0, false, wrapBackendError("entrypoint_annotations", err)
	}
	annotated := slices.Collect(annotatedSeq)
	findings, err := r.resolveNodeFacts(ctx, req, scannedNodes, provides, annotated)
	return findings, len(scannedNodes), scanTruncated, err
}

// resolveNodeFacts applies the same entry rules to catalog discovery and selected traversal nodes.
func (r *Resolver) resolveNodeFacts(ctx context.Context, req toolscontract.FindEntrypointsRequest, scannedNodes []*basetypes.Node, provides, annotated []*basetypes.Edge) ([]toolscontract.EntrypointFinding, error) {
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	targetIDs := make([]string, 0, len(provides)+len(annotated))
	for _, edge := range provides {
		if edge != nil && edge.To != "" {
			targetIDs = append(targetIDs, edge.To)
		}
	}
	for _, edge := range annotated {
		if edge != nil && edge.To != "" {
			targetIDs = append(targetIDs, edge.To)
		}
	}
	targetNodes, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, r.store, uniqueStrings(targetIDs))
	if err != nil {
		return nil, wrapBackendError("entrypoint_target_nodes", err)
	}

	byID := make(map[string]*basetypes.Node, len(scannedNodes))
	for _, node := range scannedNodes {
		if node != nil && node.ID != "" {
			byID[node.ID] = node
		}
	}
	findings := make(map[string]*toolscontract.EntrypointFinding)
	add := func(node *basetypes.Node, category, kind string, evidence toolscontract.EntrypointEvidence) {
		if node == nil || node.ID == "" || kind == "" || !entrypointAllowed(node, filter, req.IncludeTests) {
			return
		}
		finding := findings[node.ID]
		if finding == nil {
			finding = &toolscontract.EntrypointFinding{Node: nodeInfo(node), Category: category}
			findings[node.ID] = finding
		}
		if finding.Category == "" {
			finding.Category = category
		}
		finding.Kinds = appendUnique(finding.Kinds, kind)
		if evidence.Type != "" {
			finding.Evidence = appendUniqueEntrypointEvidence(finding.Evidence, evidence)
		}
	}

	for _, edge := range provides {
		if edge == nil || edge.Kind != basetypes.EdgeProvides {
			continue
		}
		source := byID[edge.From]
		if source == nil || !isCallableNode(source) || !nodeMatchesScopeFilter(source, filter) {
			continue
		}
		target := targetNodes[edge.To]
		detail := edge.To
		if target != nil && target.Name != "" {
			detail = target.Name
		}
		evidence := toolscontract.EntrypointEvidence{Type: "provides", Detail: detail, SourceNode: source.ID, EdgeKind: string(edge.Kind)}
		if isRouteContract(target) {
			evidence.ContractNode = target.ID
			add(target, toolscontract.EntrypointCategoryRoute, "api", evidence)
			continue
		}
		if isExecutionContract(target) {
			evidence.ContractNode = target.ID
			add(source, toolscontract.EntrypointCategoryContract, toolscontract.EntrypointKindContractPrefix+metaString(target, basetypes.MetaContractType), evidence)
		}
	}

	for _, edge := range annotated {
		if edge == nil || edge.Kind != basetypes.EdgeAnnotated {
			continue
		}
		node := byID[edge.From]
		if node == nil || !isCallableNode(node) || !nodeMatchesScopeFilter(node, filter) {
			continue
		}
		name := annotationName(targetNodes[edge.To], edge.To)
		if name == "" || isAPIAnnotation(name) {
			continue
		}
		if kind := runtimeAnnotationKind(name); kind != "" {
			add(node, toolscontract.EntrypointCategoryFunction, kind, toolscontract.EntrypointEvidence{Type: "annotation", Detail: name, EdgeKind: string(edge.Kind)})
		}
	}

	for _, node := range scannedNodes {
		if node == nil {
			continue
		}
		if isCallableNode(node) {
			if isMainFunction(node) {
				add(node, toolscontract.EntrypointCategoryFunction, normalizedEntrypointLanguage(node.Language)+":main", toolscontract.EntrypointEvidence{Type: "node_rule", Detail: "main function"})
			}
			if kind := conventionEntrypointKind(node); kind != "" {
				add(node, toolscontract.EntrypointCategoryFunction, kind, toolscontract.EntrypointEvidence{Type: "path_rule", Detail: node.FilePath})
			}
			continue
		}
		if req.IncludeModules && node.Kind == basetypes.KindFile {
			if kind := moduleEntrypointKind(node); kind != "" {
				add(node, toolscontract.EntrypointCategoryModule, kind, toolscontract.EntrypointEvidence{Type: "path_rule", Detail: node.FilePath})
			}
		}
	}

	result := make([]toolscontract.EntrypointFinding, 0, len(findings))
	for _, finding := range findings {
		sort.Strings(finding.Kinds)
		sort.SliceStable(finding.Evidence, func(i, j int) bool {
			if finding.Evidence[i].Type != finding.Evidence[j].Type {
				return finding.Evidence[i].Type < finding.Evidence[j].Type
			}
			if finding.Evidence[i].Detail != finding.Evidence[j].Detail {
				return finding.Evidence[i].Detail < finding.Evidence[j].Detail
			}
			if finding.Evidence[i].SourceNode != finding.Evidence[j].SourceNode {
				return finding.Evidence[i].SourceNode < finding.Evidence[j].SourceNode
			}
			if finding.Evidence[i].EdgeKind != finding.Evidence[j].EdgeKind {
				return finding.Evidence[i].EdgeKind < finding.Evidence[j].EdgeKind
			}
			return finding.Evidence[i].ContractNode < finding.Evidence[j].ContractNode
		})
		result = append(result, *finding)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Node.ID < result[j].Node.ID })
	return result, nil
}

func readScopedNodesLimited(ctx context.Context, store graph_store.ContextReader, kinds []basetypes.NodeKind, filter toolscontract.ScopeFilter, limit int) ([]*basetypes.Node, bool, error) {
	if reader, ok := store.(graph_store.ContextNodeQueryReader); ok {
		query := graph_store.NodeQuery{
			WorkspaceIDs: optionalFilter(filter.WorkspaceID),
			RepoPrefixes: optionalFilter(filter.RepoPrefix),
			ProjectIDs:   optionalFilter(filter.ProjectID),
			ScopeIDs:     optionalFilter(filter.ScopeID),
			Packages:     optionalFilter(filter.Package),
			Languages:    optionalFilter(filter.Language),
			Limit:        limit + 1,
		}
		for _, kind := range kinds {
			query.Kinds = append(query.Kinds, string(kind))
		}
		nodes, err := graph_store.ReadNodesByQueryWithoutValueFlowDiagnosticsStrict(ctx, reader, query)
		if err != nil {
			return nil, false, wrapBackendError("query_scoped_entrypoint_nodes", err)
		}
		nodes = filterNodesByScope(nodes, filter)
		sortNodes(nodes)
		truncated := limit > 0 && len(nodes) > limit
		if truncated {
			nodes = nodes[:limit]
		}
		return nodes, truncated, nil
	}
	nodes, err := readScopedNodes(ctx, store, kinds, filter)
	if err != nil {
		return nil, false, err
	}
	truncated := limit > 0 && len(nodes) > limit
	if truncated {
		nodes = nodes[:limit]
	}
	return nodes, truncated, nil
}

func isCallableNode(node *basetypes.Node) bool {
	return node != nil && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod || node.Kind == basetypes.KindClosure)
}

func isPublicCallableNode(node *basetypes.Node) bool {
	return node != nil && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod)
}

func isRouteContract(node *basetypes.Node) bool {
	return node != nil && node.Kind == basetypes.KindContract &&
		metaString(node, basetypes.MetaContractType) == basetypes.ContractHTTP &&
		metaString(node, basetypes.MetaRole) == string(basetypes.ContractRoleProvider)
}

// isExecutionContract excludes configuration, dependency and injection metadata from runtime entry classification.
func isExecutionContract(node *basetypes.Node) bool {
	if node == nil || node.Kind != basetypes.KindContract || metaString(node, basetypes.MetaRole) != basetypes.ContractRoleProvider {
		return false
	}
	switch metaString(node, basetypes.MetaContractType) {
	case basetypes.ContractHTTP, basetypes.ContractGRPC, basetypes.ContractGraphQL, basetypes.ContractWS, basetypes.ContractThrift, basetypes.ContractOpenAPI:
		return true
	default:
		return false
	}
}

func metaString(node *basetypes.Node, key string) string {
	if node == nil || node.Meta == nil {
		return ""
	}
	if value, ok := node.Meta[key].(string); ok {
		return value
	}
	return ""
}
