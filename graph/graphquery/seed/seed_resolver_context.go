package seed

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/typecandidate"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta"
	"github.com/winezer0/parser/langmeta/stdlib"
)

const (
	seedScoreExact    = 1.0
	seedScoreReceiver = 0.95
	seedScoreImport   = 0.90
	seedScoreType     = 0.70
	seedScoreName     = 0.35
)

func (r *SeedResolver) resolveCallerCalls(ctx context.Context, candidates map[string]SeedCandidate, query SeedQuery, parts seedParts, caller *basetypes.Node, bindings []graph_store.ImportBinding, receiver receiverInfo, policy SeedResolvePolicy) error {
	if caller == nil {
		return nil
	}
	edges, err := r.getOutEdges(ctx, caller.ID)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil || !seedRelationAllowed(edge.Kind, policy.Relations) {
			continue
		}
		target, err := r.getNode(ctx, edge.To)
		if err != nil {
			return err
		}
		if target != nil {
			if edge.Kind == basetypes.EdgeCalls && isResolvedCallEvidence(edge) && target.Name == parts.method {
				mergeCandidate(candidates, SeedCandidate{
					Node: target, Score: seedScoreExact, Reason: "resolved caller call edge",
				})
				continue
			}
			score, reason, ok := scoreSeedNode(target, query, parts, caller, bindings, receiver, policy.AllowFuzzy)
			if ok {
				mergeCandidate(candidates, SeedCandidate{Node: target, Score: score, Reason: reason})
			}
			continue
		}
		if !seedTargetNameMatches(edge.To, parts.method) {
			continue
		}
		candidatesFound, err := r.findCandidateNodes(ctx, query, parts, caller, bindings, receiver, policy.AllowFuzzy)
		if err != nil {
			return err
		}
		for _, candidate := range candidatesFound {
			mergeCandidate(candidates, candidate)
		}
	}
	return nil
}
func seedRelationAllowed(kind basetypes.EdgeKind, relations []basetypes.EdgeKind) bool {
	if len(relations) == 0 {
		return kind == basetypes.EdgeCalls
	}
	for _, relation := range relations {
		if relation == kind {
			return true
		}
	}
	return false
}
func (r *SeedResolver) addNameCandidates(ctx context.Context, candidates map[string]SeedCandidate, query SeedQuery, parts seedParts, caller *basetypes.Node, bindings []graph_store.ImportBinding, receiver receiverInfo, policy SeedResolvePolicy) error {
	candidatesFound, err := r.findCandidateNodes(ctx, query, parts, caller, bindings, receiver, true)
	if err != nil {
		return err
	}
	for _, candidate := range candidatesFound {
		mergeCandidate(candidates, candidate)
	}
	return nil
}
func (r *SeedResolver) findCandidateNodes(ctx context.Context, query SeedQuery, parts seedParts, caller *basetypes.Node, bindings []graph_store.ImportBinding, receiver receiverInfo, allowFuzzy bool) ([]SeedCandidate, error) {
	result := make([]SeedCandidate, 0)
	nodes, err := r.queryNodes(ctx, graph_store.NodeQuery{Names: []string{parts.method}})
	if err != nil {
		return nil, err
	}
	for _, node := range nodes {
		score, reason, ok := scoreSeedNode(node, query, parts, caller, bindings, receiver, allowFuzzy)
		if ok {
			result = append(result, SeedCandidate{
				Node: node, Score: score, Reason: reason,
				IdentityConstrained: seedCandidateIdentityConstrained(node, query, parts, bindings, receiver),
			})
		}
	}
	sortSeedCandidates(result)
	return result, nil
}

func seedCandidateIdentityConstrained(node *basetypes.Node, query SeedQuery, parts seedParts, bindings []graph_store.ImportBinding, receiver receiverInfo) bool {
	if node == nil || node.Name != parts.method {
		return false
	}
	if parts.packagePath != "" {
		return node.PkgName == parts.packagePath && (parts.typeName == "" || node.TypeName == parts.typeName)
	}
	if query.Package != "" {
		return node.PkgName == query.Package && (parts.typeName == "" || node.TypeName == parts.typeName)
	}
	if parts.typeName != "" && node.TypeName == parts.typeName {
		return true
	}
	if receiver.typeName != "" && node.TypeName == receiver.typeName && (receiver.pkgName == "" || node.PkgName == receiver.pkgName) {
		return true
	}
	if parts.receiver != "" {
		if binding, found := seedImportBinding(bindings, parts.receiver); found {
			_, exact := importBindingMatchesNode(binding, node)
			return exact
		}
	}
	return false
}
func scoreSeedNode(node *basetypes.Node, query SeedQuery, parts seedParts, caller *basetypes.Node, bindings []graph_store.ImportBinding, receiver receiverInfo, allowFuzzy bool) (float64, string, bool) {
	if node == nil || (node.Kind != basetypes.KindFunction && node.Kind != basetypes.KindMethod) || node.Name != parts.method {
		return 0, "", false
	}
	if !seedScopeMatches(node, query, caller) {
		return 0, "", false
	}
	if query.Package != "" && node.PkgName != query.Package {
		return 0, "", false
	}
	if parts.packagePath != "" && node.PkgName != parts.packagePath {
		return 0, "", false
	}
	if parts.typeName != "" && node.TypeName != parts.typeName {
		return 0, "", false
	}
	if query.TypeName != "" && node.TypeName != query.TypeName {
		return 0, "", false
	}
	if parts.packagePath != "" {
		return seedScoreExact, "package, type, and method match", true
	}
	if receiver.typeName != "" {
		if node.TypeName != receiver.typeName || (receiver.pkgName != "" && node.PkgName != receiver.pkgName) {
			return 0, "", false
		}
		return seedScoreReceiver, receiver.reason, true
	}
	if parts.receiver != "" {
		if binding, found := seedImportBinding(bindings, parts.receiver); found {
			matches, exact := importBindingMatchesNode(binding, node)
			if !matches {
				return 0, "", false
			}
			if !exact {
				return seedScoreType, "import package-name fallback", true
			}
			return seedScoreImport, "import alias and method match", true
		}
		if node.ModuleClass == basetypes.ModuleStandardLibrary || stdlib.IsStdLib(node.Language, node.PkgName) {
			return 0, "", false
		}
		if !allowFuzzy || caller == nil {
			return 0, "", false
		}
		return seedScoreType, "local receiver name fallback", true
	}
	if parts.typeName != "" {
		return seedScoreType, "type and method match", true
	}
	if !allowFuzzy {
		return 0, "", false
	}
	if node.ModuleClass == basetypes.ModuleStandardLibrary && caller != nil {
		return 0, "", false
	}
	return seedScoreName, "method name fallback", true
}
func (r *SeedResolver) contextNode(ctx context.Context, query SeedQuery) (*basetypes.Node, error) {
	if query.ContextNodeID != "" {
		return r.getNode(ctx, query.ContextNodeID)
	}
	return nil, nil
}
func (r *SeedResolver) importBindings(ctx context.Context, query SeedQuery, caller *basetypes.Node) ([]graph_store.ImportBinding, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if r.contextBinding == nil {
		return nil, nil
	}
	filePath := query.FilePath
	codeScope := scope.CodeScope{
		WorkspaceID: query.WorkspaceID,
		RepoPrefix:  query.RepoPrefix, ProjectID: query.ProjectID, ScopeID: query.ScopeID,
	}
	if caller != nil {
		filePath = caller.FilePath
		codeScope = scope.CodeScope{
			WorkspaceID: caller.WorkspaceID,
			RepoPrefix:  caller.RepoPrefix, ProjectID: caller.ProjectID, ScopeID: caller.ScopeID,
		}
	}
	if filePath == "" || codeScope.ScopeID == "" {
		return nil, nil
	}
	return r.contextBinding.ListImportBindingsInScopeContext(ctx, codeScope, filePath)
}
func (r *SeedResolver) inferReceiver(ctx context.Context, caller *basetypes.Node, query SeedQuery, receiver string) (receiverInfo, error) {
	if caller == nil || receiver == "" {
		return receiverInfo{}, nil
	}
	ownerEdges, err := r.getInEdges(ctx, caller.ID)
	if err != nil {
		return receiverInfo{}, err
	}
	for _, ownerEdge := range ownerEdges {
		if ownerEdge == nil || (ownerEdge.Kind != basetypes.EdgeMemberOf && ownerEdge.Kind != basetypes.EdgeParamOf) {
			continue
		}
		local, err := r.getNode(ctx, ownerEdge.From)
		if err != nil {
			return receiverInfo{}, err
		}
		if local == nil || local.Name != receiver || !lineBefore(local.StartLine, query.Line) {
			continue
		}
		if info, err := r.typeFromEdges(ctx, local); err != nil {
			return receiverInfo{}, err
		} else if info.typeName != "" {
			return info, nil
		}
	}
	return receiverInfo{}, nil
}
func (r *SeedResolver) typeFromEdges(ctx context.Context, local *basetypes.Node) (receiverInfo, error) {
	resolution, err := typecandidate.ResolveEffectiveType(ctx, r.contextReader, local.ID, basetypes.TypeCandidateReceiver, 0)
	if err != nil {
		return receiverInfo{}, err
	}
	nodes := make(map[string]*basetypes.Node, len(resolution.Effective))
	for _, candidate := range resolution.Effective {
		node, nodeErr := r.getNode(ctx, candidate.TargetID())
		if nodeErr != nil {
			return receiverInfo{}, nodeErr
		}
		nodes[candidate.TargetID()] = node
	}
	selected, ok := typecandidate.SelectUniqueEffectiveType(resolution, func(candidate typecandidate.Candidate) string {
		node := nodes[candidate.TargetID()]
		if node == nil {
			return ""
		}
		return node.PkgName + "\x00" + receiverTypeName(node.Name)
	})
	if ok {
		selectedNode := nodes[selected.TargetID()]
		return receiverInfo{typeName: receiverTypeName(selectedNode.Name), pkgName: selectedNode.PkgName, reason: "typed receiver match"}, nil
	}
	flow, err := typecandidate.ResolveReceiverValueFlow(ctx, r.contextReader, local.ID)
	if err != nil {
		return receiverInfo{}, err
	}
	flowNodes := make(map[string]*basetypes.Node, len(flow.Resolution.Effective))
	for _, candidate := range flow.Resolution.Effective {
		node, nodeErr := r.getNode(ctx, candidate.TargetID())
		if nodeErr != nil {
			return receiverInfo{}, nodeErr
		}
		flowNodes[candidate.TargetID()] = node
	}
	flowSelected, flowOK := typecandidate.SelectUniqueEffectiveType(flow.Resolution, func(candidate typecandidate.Candidate) string {
		node := flowNodes[candidate.TargetID()]
		if node == nil {
			return ""
		}
		return node.PkgName + "\x00" + receiverTypeName(node.Name)
	})
	if flowOK && !flow.Truncated {
		selectedNode := flowNodes[flowSelected.TargetID()]
		return receiverInfo{typeName: receiverTypeName(selectedNode.Name), pkgName: selectedNode.PkgName, reason: "receiver value-flow type"}, nil
	}
	inEdges, err := r.getInEdges(ctx, local.ID)
	if err != nil {
		return receiverInfo{}, err
	}
	for _, edge := range inEdges {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo {
			continue
		}
		callee, err := r.getNode(ctx, edge.From)
		if err != nil {
			return receiverInfo{}, err
		}
		if callee == nil {
			continue
		}
		if symbol, ok := stdlib.LookupFactoryReturn(callee.Language, callee.PkgName, callee.Name); ok {
			projection := ""
			if symbol.ContentModel != nil {
				projection = symbol.ContentModel.ResultProjection
			}
			position := basetypes.DataflowFactFromEdge(edge).ReturnIndex
			signature := langmeta.ReturnSignature{ReturnTypes: symbol.ReturnTypes, AwaitedReturnType: symbol.AwaitedReturnType, ReturnPackage: symbol.ReturnPackage, ResultProjection: projection}
			resultPackage, resultName := signature.ReceiverAt(symbol.Language, symbol.PackagePath, position,
				edge.Meta[basetypes.MetaCallResultAwaited] == true, edge.Meta[basetypes.MetaCallResultSucceeded] == true)
			if resultName == "" || resultPackage == "" {
				continue
			}
			return receiverInfo{typeName: resultName, pkgName: resultPackage, reason: "standard-library factory return type"}, nil
		}
	}
	return receiverInfo{}, nil
}
func (r *SeedResolver) allNodes(ctx context.Context) ([]*basetypes.Node, error) {
	return graph_store.ReadAllNodesStrict(ctx, r.contextReader)
}
func (r *SeedResolver) getOutEdges(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	return graph_store.ReadOutEdgesStrict(ctx, r.contextReader, nodeID)
}
func (r *SeedResolver) getInEdges(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	return graph_store.ReadInEdgesStrict(ctx, r.contextReader, nodeID)
}
