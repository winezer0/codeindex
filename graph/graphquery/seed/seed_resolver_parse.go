package seed

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

const goPointerReceiverSyntax = `\.\(\*([^)]+)\)\.`

var goPointerReceiverPattern = regexp.MustCompile(goPointerReceiverSyntax)

type seedParts struct {
	packagePath string
	typeName    string
	receiver    string
	method      string
}
type receiverInfo struct {
	typeName string
	pkgName  string
	reason   string
}

func parseSeedParts(query SeedQuery) seedParts {
	parts := seedParts{packagePath: query.Package, typeName: query.TypeName, receiver: query.Receiver}
	canonicalID := query.NodeID
	fromNodeID := canonicalID != ""
	if canonicalID == "" {
		canonicalID = query.Text
	}
	target, unresolved := repoutils.ParseUnresolvedTarget(canonicalID)
	if !unresolved {
		target = basetypes.ToNodeFromID(canonicalID)
	}
	if target.ID != "" {
		if target.PkgName != "" {
			parts.packagePath = target.PkgName
		}
		if target.TypeName != "" {
			parts.typeName = target.TypeName
		}
		if target.Method != "" {
			parts.method = target.Method
		} else {
			parts.method = target.Name
		}
		if fromNodeID && query.Text != "" {
			expression := parseSeedParts(SeedQuery{Text: query.Text})
			if parts.packagePath == "" {
				parts.packagePath = expression.packagePath
			}
			if parts.typeName == "" {
				parts.typeName = expression.typeName
			}
			if parts.receiver == "" {
				parts.receiver = expression.receiver
			}
			if parts.method == "" {
				parts.method = expression.method
			}
		}
		return parts
	}
	text := query.Text
	if text == "" {
		text = query.QualName
	}
	text = normalizeSeedTextForLanguage(query.Language, text)
	if text == "" {
		return parts
	}
	last := strings.LastIndex(text, ".")
	if last < 0 {
		parts.method = text
		return parts
	}
	parts.method = text[last+1:]
	owner := text[:last]
	second := strings.LastIndex(owner, ".")
	if second < 0 {
		if query.Language == basetypes.LanguageGo && strings.Contains(owner, "/") {
			if parts.packagePath == "" {
				parts.packagePath = owner
			}
		} else if parts.receiver == "" {
			parts.receiver = owner
		}
		return parts
	}
	if parts.typeName == "" {
		parts.typeName = owner[second+1:]
	}
	prefix := owner[:second]
	if strings.Contains(prefix, "/") {
		if parts.packagePath == "" {
			parts.packagePath = prefix
		}
	} else if parts.receiver == "" {
		parts.receiver = prefix
	}
	return parts
}
func normalizeSeedText(text string) string {
	text = strings.TrimSpace(text)
	if target, ok := repoutils.ParseUnresolvedTarget(text); ok {
		if target.QualName != "" {
			return target.QualName
		}
		if target.Method != "" {
			return target.Method
		}
		return target.Name
	}
	if strings.HasPrefix(text, basetypes.UnresolvedNodePrefix) || strings.Contains(text, "::"+basetypes.UnresolvedNodePrefix) {
		return ""
	}
	return strings.ReplaceAll(text, "::", ".")
}

func normalizeSeedTextForLanguage(language, text string) string {
	text = normalizeSeedText(text)
	if language != basetypes.LanguageGo {
		return text
	}
	return goPointerReceiverPattern.ReplaceAllString(text, ".$1.")
}
func isResolvedCallEvidence(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	switch edge.Origin {
	case basetypes.OriginLSPResolved, basetypes.OriginLSPDispatch, basetypes.OriginASTResolved:
		return true
	default:
		return basetypes.OriginScore(edge.Origin) >= 0.9
	}
}
func receiverTypeName(name string) string {
	name = strings.TrimSpace(strings.TrimPrefix(name, "*"))
	if index := strings.LastIndex(name, "."); index >= 0 {
		return name[index+1:]
	}
	return name
}
func seedTargetNameMatches(id, method string) bool {
	if method == "" {
		return false
	}
	target, unresolved := repoutils.ParseUnresolvedTarget(id)
	if !unresolved {
		target = basetypes.ToNodeFromID(id)
	}
	if target.Method != "" {
		return target.Method == method
	}
	return basetypes.UnresolvedName(id) == method || target.Name == method
}
func looksLikeExpression(text string) bool {
	return strings.Contains(text, ".") || strings.Contains(text, "::") || repoutils.IsUnresolvedTarget(text)
}
func seedImportBinding(bindings []graph_store.ImportBinding, localName string) (graph_store.ImportBinding, bool) {
	for _, binding := range bindings {
		if binding.LocalName == localName {
			return binding, true
		}
	}
	return graph_store.ImportBinding{}, false
}
func importBindingMatchesNode(binding graph_store.ImportBinding, node *basetypes.Node) (bool, bool) {
	if node == nil || binding.ImportPath == "" {
		return false, false
	}
	if node.PkgName == binding.ImportPath || strings.HasPrefix(node.QualName, binding.ImportPath+".") {
		return true, true
	}
	return binding.DeclaredPackageName != "" && node.PkgName == binding.DeclaredPackageName, false
}
func seedScopeMatches(node *basetypes.Node, query SeedQuery, contextNode *basetypes.Node) bool {
	if node == nil {
		return false
	}
	if query.RequireLanguage && (query.Language == "" || node.Language != query.Language) {
		return false
	}
	if !query.RequireLanguage && query.Language != "" && node.Language != "" && query.Language != node.Language {
		return false
	}
	if query.RepoPrefix != "" && query.RepoPrefix != node.RepoPrefix {
		return false
	}
	if query.ProjectID != "" && query.ProjectID != node.ProjectID {
		return false
	}
	if query.WorkspaceID != "" && query.WorkspaceID != node.WorkspaceID {
		return false
	}
	if query.ScopeID != "" && query.ScopeID != node.ScopeID {
		return false
	}
	if contextNode == nil {
		return true
	}
	return compatibleSeedLanguage(node.Language, contextNode.Language) &&
		node.RepoPrefix == contextNode.RepoPrefix &&
		node.WorkspaceID == contextNode.WorkspaceID &&
		node.ScopeID == contextNode.ScopeID &&
		node.ProjectID == contextNode.ProjectID
}

// compatibleSeedLanguage matches equal languages while preserving unknown-language fallback.
func compatibleSeedLanguage(left, right string) bool {
	return left == "" || right == "" || left == right
}
func lineBefore(declaration, reference int) bool {
	return reference <= 0 || declaration <= reference
}
func contextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}
func sortSeedCandidates(candidates []SeedCandidate) {
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		return candidates[i].Node.ID < candidates[j].Node.ID
	})
}
func rankedCandidates(candidates map[string]SeedCandidate, policy SeedResolvePolicy) []SeedCandidate {
	result, _ := rankedCandidatesDetailed(candidates, policy)
	return result
}

func rankedCandidatesDetailed(candidates map[string]SeedCandidate, policy SeedResolvePolicy) ([]SeedCandidate, bool) {
	result := make([]SeedCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Node == nil || candidate.Score < policy.MinScore {
			continue
		}
		result = append(result, candidate)
	}
	sortSeedCandidates(result)
	truncated := len(result) > policy.MaxCandidates
	if len(result) > policy.MaxCandidates {
		result = result[:policy.MaxCandidates]
	}
	return result, truncated
}

func eligibleSeedCandidateCount(candidates map[string]SeedCandidate, policy SeedResolvePolicy) int {
	count := 0
	for _, candidate := range candidates {
		if candidate.Node != nil && candidate.Score >= policy.MinScore {
			count++
		}
	}
	return count
}
func markAmbiguous(candidates []SeedCandidate) {
	if len(candidates) < 2 {
		return
	}
	for i := 1; i < len(candidates) && candidates[i].Score == candidates[0].Score; i++ {
		candidates[0].Ambiguous = true
		candidates[i].Ambiguous = true
	}
}
func mergeCandidate(candidates map[string]SeedCandidate, incoming SeedCandidate) {
	if incoming.Node == nil {
		return
	}
	existing, ok := candidates[incoming.Node.ID]
	if !ok || incoming.Score > existing.Score {
		candidates[incoming.Node.ID] = incoming
		return
	}
	if incoming.Score == existing.Score {
		existing.Exact = existing.Exact || incoming.Exact
		existing.ExactIdentity = existing.ExactIdentity || incoming.ExactIdentity
		existing.IdentityConstrained = existing.IdentityConstrained || incoming.IdentityConstrained
		existing.Evidence = appendUniqueStrings(existing.Evidence, incoming.Reason)
		candidates[incoming.Node.ID] = existing
	}
}
func appendUniqueStrings(values []string, additions ...string) []string {
	for _, addition := range additions {
		if addition == "" {
			continue
		}
		found := false
		for _, value := range values {
			if value == addition {
				found = true
				break
			}
		}
		if !found {
			values = append(values, addition)
		}
	}
	return values
}
