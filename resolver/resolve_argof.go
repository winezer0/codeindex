package resolver

import (
	"path/filepath"

	"github.com/winezer0/parser/basetypes"
)

// resolveArgOfByCallsite 将参数归属边对齐到同一调用点的已解析 calls 目标。
func (r *Resolver) resolveArgOfByCallsite(e *basetypes.Edge, targetName string) bool {
	if r == nil || r.graph == nil || e == nil || targetName == "" {
		return false
	}
	for call := range r.graph.EdgesByKind(basetypes.EdgeCalls) {
		if !sameCallsite(e, call) {
			continue
		}
		if !resolvedCallTargetMatches(call, targetName) {
			continue
		}
		if e.To == call.To {
			return promoteEdgeResolutionFromCall(e, call)
		}
		e.To = call.To
		e.Source = call.Source
		e.Confidence = call.Confidence
		e.Origin = call.Origin
		return true
	}
	return false
}

// sameCallsite 判断两条边是否来自同一源码调用点。
func sameCallsite(left, right *basetypes.Edge) bool {
	if left == nil || right == nil {
		return false
	}
	return filepath.ToSlash(left.SourceFile) == filepath.ToSlash(right.SourceFile) && left.Line == right.Line
}

// resolvedCallTargetMatches 判断调用目标是否已解析并匹配指定符号名。
func resolvedCallTargetMatches(call *basetypes.Edge, targetName string) bool {
	if call == nil || basetypes.IsUnresolvedTarget(call.To) {
		return false
	}
	tn := basetypes.ParseUnifiedNodeID(call.To)
	method := tn.Method
	if method == "" {
		method = tn.Name
	}
	return method == targetName
}

// promoteEdgeResolutionFromCall 将同调用点数据流边的置信度来源提升到已解析调用边。
func promoteEdgeResolutionFromCall(edge, call *basetypes.Edge) bool {
	if edge == nil || call == nil || edge.Origin == call.Origin {
		return false
	}
	edge.Source = call.Source
	edge.Confidence = call.Confidence
	edge.Origin = call.Origin
	return true
}
