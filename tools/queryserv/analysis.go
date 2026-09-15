package queryserv

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery/typecandidate"
	"github.com/winezer0/codeindex/pkg/excludes"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// ResolveTypeEvidence returns one source slot through the canonical type query.
func (s *Service) ResolveTypeEvidence(ctx context.Context, req toolscontract.TypeResolutionRequest) (toolscontract.TypeResolutionResult, error) {
	if req.SourceID == "" {
		return toolscontract.TypeResolutionResult{}, toolscontract.ErrEmptyQuery
	}
	if !validTypeCandidateRole(req.Role) || req.ReturnPosition < 0 || (req.Role != basetypes.TypeCandidateReturn && req.ReturnPosition != 0) {
		return toolscontract.TypeResolutionResult{}, fmt.Errorf("resolve type evidence: invalid type slot")
	}
	mode := req.Mode
	if mode == "" {
		mode = toolscontract.TypeEvidenceQueryAll
	}
	if !validTypeEvidenceQueryMode(mode) {
		return toolscontract.TypeResolutionResult{}, fmt.Errorf("resolve type evidence: invalid query mode %q", mode)
	}
	node, err := s.store.GetNodeContext(ctx, req.SourceID)
	if err != nil {
		return toolscontract.TypeResolutionResult{}, wrapBackendError("resolve_type_evidence_node", err)
	}
	if node == nil {
		return toolscontract.TypeResolutionResult{}, toolscontract.ErrNodeNotFound
	}
	resolution, err := typecandidate.ResolveEffectiveType(ctx, s.store, req.SourceID, req.Role, req.ReturnPosition)
	if err != nil {
		return toolscontract.TypeResolutionResult{}, wrapBackendError("resolve_type_evidence", err)
	}
	return projectTypeResolution(resolution, mode), nil
}

func validTypeCandidateRole(role basetypes.TypeCandidateRole) bool {
	switch role {
	case basetypes.TypeCandidateValue, basetypes.TypeCandidateParameter, basetypes.TypeCandidateReceiver, basetypes.TypeCandidateReturn:
		return true
	default:
		return false
	}
}

func validTypeEvidenceQueryMode(mode toolscontract.TypeEvidenceQueryMode) bool {
	switch mode {
	case toolscontract.TypeEvidenceQueryAll, toolscontract.TypeEvidenceQueryDeclared, toolscontract.TypeEvidenceQueryInferred, toolscontract.TypeEvidenceQueryFallback:
		return true
	default:
		return false
	}
}

func projectTypeResolution(resolution typecandidate.Resolution, mode toolscontract.TypeEvidenceQueryMode) toolscontract.TypeResolutionResult {
	filtered := filterTypeCandidatesByMode(resolution.Candidates, mode)
	projected := typecandidate.ResolveCandidateSet(filtered, resolution.Slots)
	projected.Capacity = resolution.Capacity
	return toolscontract.TypeResolutionResult{
		Candidates: typeCandidateInfos(filtered), Effective: typeCandidateInfos(projected.Effective), Slots: projected.Slots,
		Capacity: projected.Capacity, Conflicts: typeConflictInfos(projected.Conflicts), UsedFallback: projected.UsedFallback,
	}
}

func filterTypeCandidatesByMode(candidates []typecandidate.Candidate, mode toolscontract.TypeEvidenceQueryMode) []typecandidate.Candidate {
	result := make([]typecandidate.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if typeCandidateMatchesMode(candidate, mode) {
			result = append(result, candidate)
		}
	}
	return result
}

func typeCandidateMatchesMode(candidate typecandidate.Candidate, mode toolscontract.TypeEvidenceQueryMode) bool {
	fallback := candidate.Evidence.Source == basetypes.TypeEvidenceSourceFallback
	inferred := candidate.Evidence.Level == basetypes.TypeEvidenceInferred || candidate.Evidence.Level == basetypes.TypeEvidenceSemantic || candidate.Evidence.Level == basetypes.TypeEvidenceTextual
	switch mode {
	case toolscontract.TypeEvidenceQueryDeclared:
		return !fallback && !inferred
	case toolscontract.TypeEvidenceQueryInferred:
		return !fallback && inferred
	case toolscontract.TypeEvidenceQueryFallback:
		return fallback
	default:
		return true
	}
}

func typeCandidateInfos(candidates []typecandidate.Candidate) []toolscontract.TypeCandidateInfo {
	result := make([]toolscontract.TypeCandidateInfo, 0, len(candidates))
	for _, candidate := range candidates {
		result = append(result, toolscontract.TypeCandidateInfo{
			SourceID: candidate.SourceID, Target: candidate.Target, Role: candidate.Role, ReturnPosition: candidate.ReturnPosition,
			Raw: candidate.Raw, Annotation: candidate.Annotation, Evidence: candidate.Evidence,
			Classification: toolscontract.TypeClassificationInfo{
				ModuleClass: candidate.Classification.ModuleClass, State: basetypes.ResolutionStateName(candidate.Classification.State), Relation: candidate.Classification.Relation,
				Evidence: candidate.Classification.Evidence, Boundary: candidate.Classification.Boundary,
			},
			Reason: candidate.Reason,
		})
	}
	return result
}

func typeConflictInfos(conflicts []typecandidate.TypeConflict) []toolscontract.TypeConflictInfo {
	result := make([]toolscontract.TypeConflictInfo, 0, len(conflicts))
	for _, conflict := range conflicts {
		result = append(result, toolscontract.TypeConflictInfo{CanonicalKeys: append([]string(nil), conflict.CanonicalKeys...), Candidates: typeCandidateInfos(conflict.Candidates)})
	}
	return result
}

var hotspotNodeKinds = []basetypes.NodeKind{
	basetypes.KindFunction,
	basetypes.KindMethod,
}

var entrypointCallableNodeKinds = []basetypes.NodeKind{
	basetypes.KindFunction,
	basetypes.KindMethod,
	// Lambda/arrow nodes can be the handler of a framework route (for
	// example ASP.NET minimal APIs). They are scanned as route-handler facts,
	// but are not returned as code entry points or hotspot candidates.
	basetypes.KindClosure,
}

// FindEntrypoints 查找由持久化契约事实、运行时注解、框架约定或语言级
// main 函数推导出的代码入口。
//
// 入参：
//   - req：仓库范围、是否包含测试代码和结果数量限制。
//
// 返回值：
//   - toolscontract.FindEntrypointsResult：按节点 ID 稳定排序的入口点和图证据。
//   - error：当前实现不产生运行时错误，保留以统一调用约定。
func (s *Service) FindEntrypoints(ctx context.Context, req toolscontract.FindEntrypointsRequest) (toolscontract.FindEntrypointsResult, error) {
	limit := clampLimit(req.Limit)
	findings, scanned, scanTruncated, err := s.resolveCodeEntrypoints(ctx, req)
	if err != nil {
		return toolscontract.FindEntrypointsResult{}, err
	}
	total := len(findings)
	start := max(0, req.Offset)
	if start > total {
		start = total
	}
	end := min(start+limit, total)
	truncated := start+limit < total
	findings = findings[start:end]
	result := toolscontract.FindEntrypointsResult{Findings: findings, Total: total, TotalExact: !scanTruncated, ScannedNodes: scanned, Truncated: scanTruncated}
	if scanTruncated {
		result.TruncationReason = truncationScanBudget
	}
	if truncated {
		result.Truncated = true
		result.TruncationReason = truncationLimit
	}
	return result, nil
}

func entrypointAllowed(node *basetypes.Node, filter toolscontract.ScopeFilter, includeTests bool) bool {
	return nodeMatchesScopeFilter(node, filter) && (includeTests || !isTestNode(node))
}

// isTestNode detects test code by file naming conventions across multiple languages.
func isTestNode(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	if excludes.IsTestPath(node.FilePath) {
		return true
	}
	name := node.Name
	switch {
	// Go test symbols are test code even when their file has a normal name.
	case strings.EqualFold(node.Language, "go") && (strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Benchmark") || strings.HasPrefix(name, "Example")):
		return true
	case strings.EqualFold(node.Language, "python") && strings.HasPrefix(name, "test_"):
		return true
	// Rust: #[cfg(test)] module convention
	case strings.EqualFold(node.Language, "rust") && strings.HasPrefix(name, "test_"):
		return true
	}
	return false
}
func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}
