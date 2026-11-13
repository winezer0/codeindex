package flowhttp

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/pkg/textsearch"
	nativeanchor "github.com/winezer0/codeindex/ruleengine/codeanchor"
	"github.com/winezer0/codeindex/ruleengine/rule"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

const (
	flowCodeMaxFiles     = 100000
	flowCodeMaxMatches   = 10000
	flowCodeMaxPerMatch  = 1000
	flowCodeMaxFileBytes = int64(4 << 20)
)

type flowAnchorResolveRequest struct {
	SourcePatterns []string `json:"source_patterns,omitempty"`
	SinkPatterns   []string `json:"sink_patterns,omitempty"`
	WorkspaceID    string   `json:"workspace_id,omitempty"`
	RepoPrefix     string   `json:"repo_prefix,omitempty"`
	ProjectID      string   `json:"project_id,omitempty"`
	ScopeID        string   `json:"scope_id,omitempty"`
	Package        string   `json:"package,omitempty"`
	NodeKinds      []string `json:"node_kinds,omitempty"`
}

// AnchorResolveResponse preserves source occurrences and selectable flow anchors.
type AnchorResolveResponse struct {
	Occurrences []flowAnchorOccurrence `json:"occurrences"`
	Gaps        []string               `json:"gaps,omitempty"`
	Truncated   bool                   `json:"truncated"`
}

type flowAnchorOccurrence struct {
	PatternID  string                `json:"pattern_id"`
	Role       string                `json:"role"`
	Location   codeFlowLocation      `json:"location"`
	Code       string                `json:"code,omitempty"`
	Status     string                `json:"status"`
	Candidates []flowAnchorCandidate `json:"candidates"`
	Gaps       []string              `json:"gaps,omitempty"`
}

type flowAnchorCandidate struct {
	Node        *graphview.Node            `json:"node"`
	Kind        string                     `json:"kind"`
	Relation    nativeanchor.RangeRelation `json:"relation,omitempty"`
	Queryable   bool                       `json:"queryable"`
	Recommended bool                       `json:"recommended"`
	Reason      string                     `json:"reason"`
}

const (
	anchorKindSourceMatch     = "source_match"
	anchorKindCallTarget      = "call_target"
	anchorPatternsRequired    = "source_patterns or sink_patterns is required"
	anchorProjectRequired     = "code anchor search requires an active project root"
	anchorCodeSearchTruncated = "code_search_truncated"
	anchorStructuralContainer = "structural_container"
	anchorContractAtMatch     = "contract_at_match"
	anchorEnclosingCallable   = "enclosing_callable"
)

// resolveFlowAnchors returns selectable graph candidates for source-code matches.
func (s *handler) resolveFlowAnchors(w http.ResponseWriter, r *http.Request) {
	var input flowAnchorResolveRequest
	if err := httpapi.DecodeJSONBody(w, r, &input); err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	input.SourcePatterns = normalizeFlowPatterns(input.SourcePatterns)
	input.SinkPatterns = normalizeFlowPatterns(input.SinkPatterns)
	if len(input.SourcePatterns) == 0 && len(input.SinkPatterns) == 0 {
		httpapi.WriteError(w, http.StatusBadRequest, errors.New(anchorPatternsRequired))
		return
	}
	var result AnchorResolveResponse
	err := s.state.WithConnectionService(r.Context(), func(service *codequery.Service, connection workspace.ProjectView) error {
		var resolveErr error
		result, resolveErr = resolveCodeAnchorOccurrences(r.Context(), service, connection.Root, input)
		return resolveErr
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func resolveCodeAnchorOccurrences(ctx context.Context, service *codequery.Service, sourceRoot string, input flowAnchorResolveRequest) (AnchorResolveResponse, error) {
	if strings.TrimSpace(sourceRoot) == "" {
		return AnchorResolveResponse{}, errors.New(anchorProjectRequired)
	}
	patterns := make([]textsearch.Pattern, 0, len(input.SourcePatterns)+len(input.SinkPatterns))
	owners := make(map[string]codePatternOwner)
	appendPatterns := func(role rule.EndpointRole, values []string) {
		for index, expression := range values {
			id := string(role) + ":" + formatPatternIndex(index)
			patterns = append(patterns, textsearch.Pattern{ID: id, Expression: expression})
			owners[id] = codePatternOwner{role: role}
		}
	}
	appendPatterns(rule.EndpointSource, input.SourcePatterns)
	appendPatterns(rule.EndpointSink, input.SinkPatterns)
	searcher, err := textsearch.New(textsearch.Options{})
	if err != nil {
		return AnchorResolveResponse{}, err
	}
	searchResult, err := searcher.Execute(ctx, textsearch.Plan{
		Root: sourceRoot, Patterns: patterns,
		Policy: textsearch.FilePolicy{SkipSymlinks: true, SkipBinary: true, NormalizeNewlines: true},
		Budget: textsearch.Budget{MaxFiles: flowCodeMaxFiles, MaxFileBytes: flowCodeMaxFileBytes, MaxMatches: flowCodeMaxMatches, MaxMatchesPerPattern: flowCodeMaxPerMatch, Workers: 1, QueueSize: 16},
		Mode:   textsearch.MatchWholeFile, Emission: textsearch.EmitPerOccurrence, Errors: textsearch.ErrorPartial,
	})
	if err != nil {
		return AnchorResolveResponse{}, err
	}
	result := AnchorResolveResponse{Occurrences: make([]flowAnchorOccurrence, 0, len(searchResult.Matches)), Truncated: searchResult.Diagnostics.Truncated}
	for _, issue := range searchResult.Diagnostics.Issues {
		result.Gaps = appendUniqueStrings(result.Gaps, issue.Code)
	}
	if result.Truncated {
		result.Gaps = appendUniqueStrings(result.Gaps, anchorCodeSearchTruncated)
	}
	callGraphs := make(map[string]toolscontract.GraphContextResult)
	for _, match := range searchResult.Matches {
		owner, ok := owners[match.PatternID]
		if !ok {
			continue
		}
		location := codeFlowLocation{FilePath: match.FilePath, StartLine: match.StartLine, StartCol: match.StartColumn, EndLine: match.EndLine, EndCol: match.EndColumn, Role: string(owner.role)}
		resolution, resolveErr := nativeanchor.Resolve(ctx, service, nativeanchor.ResolveRequest{
			Range:      nativeanchor.SourceRange{FilePath: location.FilePath, StartLine: location.StartLine, StartCol: location.StartCol, EndLine: location.EndLine, EndCol: location.EndCol},
			SourceRoot: sourceRoot, WorkspaceID: input.WorkspaceID, RepoPrefix: input.RepoPrefix, ProjectID: input.ProjectID, ScopeID: input.ScopeID,
		})
		if resolveErr != nil {
			return AnchorResolveResponse{}, resolveErr
		}
		packageAnchors := filterAnchorCandidates(resolution.Candidates, input.Package, nil)
		occurrence := flowAnchorOccurrence{
			PatternID:  match.PatternID,
			Role:       string(owner.role),
			Location:   location,
			Code:       readCodeMatchLine(sourceRoot, location),
			Status:     resolution.Status,
			Gaps:       append([]string(nil), resolution.GapCodes...),
			Candidates: presentAnchorCandidates(filterAnchorCandidates(packageAnchors, "", input.NodeKinds)),
		}
		targets, targetErr := appendCallTargetCandidates(ctx, service, callTargetRequest{location: location, anchors: packageAnchors, candidates: occurrence.Candidates, nodeKinds: input.NodeKinds, cache: callGraphs})
		if targetErr != nil {
			return result, targetErr
		}
		occurrence.Candidates = targets.candidates
		if targets.incomplete {
			result.Truncated = true
			occurrence.Gaps = appendUniqueStrings(occurrence.Gaps, anchorCallContextIncomplete)
			result.Gaps = appendUniqueStrings(result.Gaps, anchorCallContextIncomplete)
		}
		if len(occurrence.Candidates) == 0 {
			continue
		}
		result.Occurrences = append(result.Occurrences, occurrence)
	}
	return result, nil
}

type codePatternOwner struct {
	role rule.EndpointRole
}

// formatPatternIndex returns a stable suffix for one request-local pattern.
func formatPatternIndex(index int) string {
	return strconv.Itoa(index)
}

// normalizeFlowPatterns trims, removes empty values, and preserves first occurrence order.
func normalizeFlowPatterns(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// filterAnchorCandidates applies the same package and node-kind filters as NODE search.
func filterAnchorCandidates(candidates []nativeanchor.Candidate, packageName string, nodeKinds []string) []nativeanchor.Candidate {
	allowedPackages := make(map[string]struct{})
	for _, name := range strings.Split(packageName, ",") {
		if name = strings.TrimSpace(name); name != "" {
			allowedPackages[strings.ToLower(name)] = struct{}{}
		}
	}
	allowedKinds := make(map[string]struct{}, len(nodeKinds))
	for _, kind := range nodeKinds {
		allowedKinds[kind] = struct{}{}
	}
	result := make([]nativeanchor.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		node := candidate.MatchedNode
		if node == nil {
			node = candidate.CallableNode
		}
		if node == nil {
			continue
		}
		if len(allowedPackages) > 0 {
			if _, ok := allowedPackages[strings.ToLower(node.Package)]; !ok {
				continue
			}
		}
		if len(allowedKinds) > 0 {
			if _, ok := allowedKinds[string(node.Kind)]; !ok {
				continue
			}
		}
		result = append(result, candidate)
	}
	return result
}

func presentAnchorCandidates(candidates []nativeanchor.Candidate) []flowAnchorCandidate {
	result := make([]flowAnchorCandidate, 0, len(candidates))
	best := -1
	for _, candidate := range candidates {
		node := candidate.MatchedNode
		relation := candidate.Relation
		if node == nil {
			node = candidate.CallableNode
			relation = nativeanchor.RelationEnclosing
		}
		if node == nil {
			continue
		}
		displayNode := graphview.PresentNode(*node)
		queryable := anchorNodeQueryable(displayNode)
		if !queryable {
			continue
		}
		score := anchorRecommendationScore(displayNode, relation, queryable)
		if score > best {
			best = score
		}
		result = append(result, flowAnchorCandidate{Node: displayNode, Kind: anchorKindSourceMatch, Relation: relation, Queryable: queryable, Reason: anchorCandidateReason(displayNode, relation, queryable)})
	}
	for index := range result {
		result[index].Recommended = best >= 0 && anchorRecommendationScore(result[index].Node, result[index].Relation, result[index].Queryable) == best
	}
	sort.SliceStable(result, func(i, j int) bool { return anchorCandidateLess(result[i], result[j]) })
	return result
}

func anchorCandidateLess(left, right flowAnchorCandidate) bool {
	if left.Recommended != right.Recommended {
		return left.Recommended
	}
	if left.Kind != right.Kind {
		return left.Kind == anchorKindCallTarget
	}
	if rank := anchorRelationRank(left.Relation) - anchorRelationRank(right.Relation); rank != 0 {
		return rank < 0
	}
	if rank := anchorNodeKindRank(left.Node) - anchorNodeKindRank(right.Node); rank != 0 {
		return rank < 0
	}
	if left.Node.FilePath != right.Node.FilePath {
		return left.Node.FilePath < right.Node.FilePath
	}
	if left.Node.StartLine != right.Node.StartLine {
		return left.Node.StartLine < right.Node.StartLine
	}
	leftName, rightName := left.Node.QualName, right.Node.QualName
	if leftName == "" {
		leftName = left.Node.Name
	}
	if rightName == "" {
		rightName = right.Node.Name
	}
	if leftName != rightName {
		return leftName < rightName
	}
	return left.Node.ID < right.Node.ID
}

func anchorRelationRank(relation nativeanchor.RangeRelation) int {
	switch relation {
	case nativeanchor.RelationExact:
		return 0
	case nativeanchor.RelationContained:
		return 1
	case nativeanchor.RelationEnclosing:
		return 2
	default:
		return 3
	}
}

func anchorNodeKindRank(node *graphview.Node) int {
	if node != nil && basetypes.IsCallableNodeKind(basetypes.NodeKind(node.Kind)) {
		return 0
	}
	return 1
}

func anchorNodeQueryable(node *graphview.Node) bool {
	if node == nil || node.ID == "" {
		return false
	}
	switch basetypes.NodeKind(node.Kind) {
	case basetypes.KindFile, basetypes.KindPackage, basetypes.KindModule:
		return false
	default:
		return true
	}
}

func anchorRecommendationScore(node *graphview.Node, relation nativeanchor.RangeRelation, queryable bool) int {
	if !queryable || node == nil {
		return -1
	}
	score := 0
	switch relation {
	case nativeanchor.RelationExact:
		score += 300
	case nativeanchor.RelationContained:
		score += 200
	case nativeanchor.RelationEnclosing:
		score += 100
	}
	kind := basetypes.NodeKind(node.Kind)
	switch {
	case kind == basetypes.KindContract:
		score += 50
	case basetypes.IsValueLikeNodeKind(kind):
		score += 40
	case basetypes.IsCallableNodeKind(kind):
		score += 30
	case kind == basetypes.KindEvent:
		score += 20
	default:
		score += 10
	}
	return score
}

func anchorCandidateReason(node *graphview.Node, relation nativeanchor.RangeRelation, queryable bool) string {
	if !queryable {
		return anchorStructuralContainer
	}
	if node != nil && basetypes.NodeKind(node.Kind) == basetypes.KindContract && relation == nativeanchor.RelationExact {
		return anchorContractAtMatch
	}
	if relation == nativeanchor.RelationEnclosing {
		return anchorEnclosingCallable
	}
	return string(relation)
}

func readCodeMatchLine(sourceRoot string, location codeFlowLocation) string {
	path := httpapi.ProjectFile(sourceRoot, location.FilePath)
	if path == "" || location.StartLine < 1 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if location.StartLine > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[location.StartLine-1])
}
