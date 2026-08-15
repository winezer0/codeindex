package graphquery

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const (
	seedScoreExact    = 1.0
	seedScoreReceiver = 0.95
	seedScoreImport   = 0.90
	seedScoreType     = 0.70
	seedScoreName     = 0.35
)

func (r *SeedResolver) resolveCallerCalls(candidates map[string]SeedCandidate, query SeedQuery, parts seedParts, caller *basetypes.Node, bindings []graph_store.ImportBinding, receiver receiverInfo, policy SeedResolvePolicy) {
	if caller == nil {
		return
	}
	for _, edge := range r.reader.GetOutEdges(caller.ID) {
		if edge == nil || !seedRelationAllowed(edge.Kind, policy.Relations) {
			continue
		}
		target := r.reader.GetNode(edge.To)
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
		for _, candidate := range r.findCandidateNodes(query, parts, caller, bindings, receiver, policy.AllowFuzzy) {
			mergeCandidate(candidates, candidate)
		}
	}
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

func (r *SeedResolver) addNameCandidates(candidates map[string]SeedCandidate, query SeedQuery, parts seedParts, caller *basetypes.Node, bindings []graph_store.ImportBinding, receiver receiverInfo, policy SeedResolvePolicy) {
	for _, candidate := range r.findCandidateNodes(query, parts, caller, bindings, receiver, true) {
		mergeCandidate(candidates, candidate)
		// Exact location filtering must see every fuzzy candidate before truncation.
		if len(candidates) >= policy.MaxCandidates && !hasExactSeedLocation(query) {
			return
		}
	}
}

func (r *SeedResolver) findCandidateNodes(query SeedQuery, parts seedParts, caller *basetypes.Node, bindings []graph_store.ImportBinding, receiver receiverInfo, allowFuzzy bool) []SeedCandidate {
	result := make([]SeedCandidate, 0)
	for _, node := range r.reader.AllNodes() {
		score, reason, ok := scoreSeedNode(node, query, parts, caller, bindings, receiver, allowFuzzy)
		if ok {
			result = append(result, SeedCandidate{Node: node, Score: score, Reason: reason})
		}
	}
	sortSeedCandidates(result)
	return result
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
		if node.Source == basetypes.SourceStd || node.PkgName == "database/sql" {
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
	if node.Source == basetypes.SourceStd && caller != nil {
		return 0, "", false
	}
	return seedScoreName, "method name fallback", true
}

func (r *SeedResolver) contextNode(query SeedQuery) *basetypes.Node {
	if query.ContextNodeID != "" {
		return r.reader.GetNode(query.ContextNodeID)
	}
	return nil
}

func (r *SeedResolver) importBindings(query SeedQuery, caller *basetypes.Node) ([]graph_store.ImportBinding, error) {
	if r.binding == nil {
		return nil, nil
	}
	filePath, repoPrefix, projectID := query.FilePath, query.RepoPrefix, query.ProjectID
	if caller != nil {
		filePath = caller.FilePath
		if repoPrefix == "" {
			repoPrefix = caller.RepoPrefix
		}
		if projectID == "" {
			projectID = caller.ProjectID
		}
	}
	if filePath == "" {
		return nil, nil
	}
	return r.binding.ListImportBindings(repoPrefix, projectID, filePath)
}

func (r *SeedResolver) inferReceiver(caller *basetypes.Node, query SeedQuery, receiver string) receiverInfo {
	if caller == nil || receiver == "" {
		return receiverInfo{}
	}
	for _, ownerEdge := range r.reader.GetInEdges(caller.ID) {
		if ownerEdge == nil || (ownerEdge.Kind != basetypes.EdgeMemberOf && ownerEdge.Kind != basetypes.EdgeParamOf) {
			continue
		}
		local := r.reader.GetNode(ownerEdge.From)
		if local == nil || local.Name != receiver || !lineBefore(local.StartLine, query.Line) {
			continue
		}
		if info := r.typeFromEdges(local); info.typeName != "" {
			return info
		}
	}
	return receiverInfo{}
}

func (r *SeedResolver) typeFromEdges(local *basetypes.Node) receiverInfo {
	for _, edge := range r.reader.GetOutEdges(local.ID) {
		if edge == nil || edge.Kind != basetypes.EdgeTypedAs {
			continue
		}
		if node := r.reader.GetNode(edge.To); node != nil {
			return receiverInfo{typeName: receiverTypeName(node.Name), pkgName: node.PkgName, reason: "typed receiver match"}
		}
	}
	for _, edge := range r.reader.GetInEdges(local.ID) {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo {
			continue
		}
		callee := r.reader.GetNode(edge.From)
		if callee == nil {
			continue
		}
		if callee.PkgName == "database/sql" && callee.Name == "Open" {
			return receiverInfo{typeName: "DB", pkgName: "database/sql", reason: "database/sql.Open return type"}
		}
	}
	return receiverInfo{}
}
