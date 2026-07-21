package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const (
	confidenceBandHigh   = "high"
	confidenceBandMedium = "medium"
	confidenceBandLow    = "low"
	confidenceBandUnset  = "unset"
)

// ResolutionReport 汇总 resolver 结果质量信号，不将 resolved 数量等同于语义准确率。
type ResolutionReport struct {
	TotalRelations        int
	ResolvedRelations     int
	UnresolvedRelations   int
	ExternalRelations     int
	LowConfidenceResolved int
	ByOrigin              map[string]int
	ByConfidenceBand      map[string]int
}

// ResolutionRate 返回非 unresolved 关系占比。
func (report ResolutionReport) ResolutionRate() float64 {
	if report.TotalRelations == 0 {
		return 1
	}
	return float64(report.ResolvedRelations) / float64(report.TotalRelations)
}

// Merge 合并另一份报告，供多仓库索引汇总使用。
func (report *ResolutionReport) Merge(other ResolutionReport) {
	if report.ByOrigin == nil {
		report.ByOrigin = make(map[string]int)
	}
	if report.ByConfidenceBand == nil {
		report.ByConfidenceBand = make(map[string]int)
	}
	report.TotalRelations += other.TotalRelations
	report.ResolvedRelations += other.ResolvedRelations
	report.UnresolvedRelations += other.UnresolvedRelations
	report.ExternalRelations += other.ExternalRelations
	report.LowConfidenceResolved += other.LowConfidenceResolved
	mergeCounts(report.ByOrigin, other.ByOrigin)
	mergeCounts(report.ByConfidenceBand, other.ByConfidenceBand)
}

// mergeCounts 合并字符串计数映射。
func mergeCounts(target, source map[string]int) {
	for key, count := range source {
		target[key] += count
	}
}

// BuildResolutionReport 基于结构化边字段汇总解析状态和置信度分布。
func BuildResolutionReport(graph graph_store.Store) ResolutionReport {
	report := ResolutionReport{
		ByOrigin:         make(map[string]int),
		ByConfidenceBand: make(map[string]int),
	}
	if graph == nil {
		return report
	}
	for _, edge := range graph.AllEdges() {
		if edge == nil || edge.Kind == basetypes.EdgeImports {
			continue
		}
		report.addEdge(edge)
	}
	return report
}

// addEdge 将单条非 import 关系计入报告。
func (report *ResolutionReport) addEdge(edge *basetypes.Edge) {
	report.TotalRelations++
	report.ByOrigin[edge.Origin]++
	report.ByConfidenceBand[confidenceBand(edge.Confidence)]++
	if basetypes.IsExternalSource(edge.Source) {
		report.ExternalRelations++
	}
	if isUnresolvedRelation(edge) {
		report.UnresolvedRelations++
		return
	}
	report.ResolvedRelations++
	if edge.Confidence > 0 && edge.Confidence <= ConfidenceGlobalFallback {
		report.LowConfidenceResolved++
	}
}

// isUnresolvedRelation 判断关系目标是否仍是 resolver 占位符。
func isUnresolvedRelation(edge *basetypes.Edge) bool {
	return strings.HasPrefix(edge.To, unresolvedPrefix) || isCanonicalUnresolvedTarget(edge.To)
}

// confidenceBand 将置信度映射到统一层级。
func confidenceBand(confidence float64) string {
	switch {
	case confidence >= ConfidenceReachableImport:
		return confidenceBandHigh
	case confidence >= ConfidenceWorkspaceMatch:
		return confidenceBandMedium
	case confidence > 0:
		return confidenceBandLow
	default:
		return confidenceBandUnset
	}
}
