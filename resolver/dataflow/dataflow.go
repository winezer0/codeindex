// Package dataflow provides data-flow edge rewrite passes for the resolver phase.
package dataflow

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// MaterializeParams runs after the normal call resolver pass,
// promoting placeholder targets carried by EdgeArgOf and EdgeReturnsTo edges to concrete graph IDs.
//
// The Go dataflow extractor (see internal/parser/languages/go_dataflow.go) emits these edges with
// the callee side carrying `UNRS::` text — identical to the promotion form known to the call resolver.
// After Resolver.ResolveAll runs, each placeholder side is rewritten to a real function/method node ID;
// this pass then:
//
//  1. EdgeArgOf — connects the now-resolved To (function/method node) with its incoming EdgeParamOf edges,
//     finds the parameter node at the recorded position (Meta[basetypes.MetaArgPosition]), and rewrites
//     the edge target to the parameter node ID. When no matching parameter exists (variadic position
//     exceeds declared count, external callee signature mismatch, etc.), the edge remains pointing to
//     the function node — still a useful dataflow hop.
//
//  2. EdgeReturnsTo — connects the placeholder From (currently the enclosing caller's function ID)
//     with the resolved EdgeCalls edge from the same caller and line, and rewrites From to the resolved
//     callee. When no matching call edge is found, falls back to retaining the placeholder (rare;
//     usually means the call resolver also refused to promote that call edge).
//
// Both rewrite paths use graph.RemoveEdge + graph.AddEdge to keep shard buckets / inverted indexes
// consistent with the new (From, To, Kind, Line) tuple. Edges whose metadata no longer matches their
// state are stripped of dataflow markers, making re-running this pass a no-op.
func MaterializeParams(ctx context.Context, g graph_store.Store) {
	if g == nil {
		return
	}
	// Collect rewrites first to avoid modifying the graph during EdgesByKind iteration.
	var argEdges, retEdges []*basetypes.Edge
	for e := range graph_store.ReadEdgesByKindOrZero(ctx, g, basetypes.EdgeArgOf) {
		argEdges = append(argEdges, e)
	}
	for e := range graph_store.ReadEdgesByKindOrZero(ctx, g, basetypes.EdgeReturnsTo) {
		retEdges = append(retEdges, e)
	}
	// Apply rewrites after iteration completes.
	for _, e := range argEdges {
		rewriteArgOf(ctx, g, e)
	}
	for _, e := range retEdges {
		rewriteReturnsTo(ctx, g, e)
	}
}

// rewriteArgOf iterates over the incoming param_of edges of the resolved callee,
// and promotes the edge target from the function node to the parameter node at the recorded position.
// Edges already pointing to a parameter node remain unchanged.
func rewriteArgOf(ctx context.Context, g graph_store.Store, e *basetypes.Edge) {
	if e == nil || e.Meta == nil {
		return
	}
	pos, ok := argPositionFromMeta(e.Meta)
	if !ok {
		return
	}
	to := e.To
	if strings.Contains(to, "#param:") {
		return
	}
	if basetypes.IsUnresolvedTarget(to) || basetypes.IsExternalSource(e.Source) {
		return
	}
	calleeID := to
	paramID := paramNodeAtPosition(g, calleeID, pos)
	if paramID == "" {
		return
	}
	_, _ = graph_store.RewriteEdgeTarget(ctx, g, e, paramID)
}

// rewriteReturnsTo promotes the placeholder From by connecting the resolved EdgeCalls edge
// from the same caller and line.
func rewriteReturnsTo(ctx context.Context, g graph_store.Store, e *basetypes.Edge) {
	if e == nil || e.Meta == nil {
		return
	}
	_, markedCallResult := e.Meta[basetypes.MetaReturnsToCall]
	calleeText, _ := e.Meta[basetypes.MetaCalleeTarget].(string)
	if !markedCallResult && strings.TrimSpace(calleeText) == "" {
		return
	}
	callLine, _ := intFromMeta(e.Meta, basetypes.MetaCallLine)
	if callLine == 0 {
		callLine = e.Line
	}
	callerID := e.From
	resolvedCallee := findCallTarget(g, callerID, callLine, calleeText)
	if resolvedCallee == "" {
		return
	}
	oldFrom := e.From
	removed, err := g.RemoveEdgeContext(ctx, oldFrom, e.To, e.Kind)
	if err != nil || !removed {
		return
	}
	e.From = resolvedCallee
	_ = g.AddEdgeContext(ctx, e)
}

// findCallTarget returns the resolved To of the EdgeCalls edge emitted from callerID at the given line.
// When `calleeText` is non-empty, it is used as a tiebreaker against the original unresolved target
// string used at extraction time, so that when two calls are on the same line, the wrong call is not
// promoted. Otherwise falls back to the first match.
func findCallTarget(g graph_store.Store, callerID string, line int, calleeText string) string {
	out := graph_store.ReadOutEdgesOrZero(context.Background(), g, callerID)
	var fallback string
	for _, e := range out {
		if e.Kind != basetypes.EdgeCalls {
			continue
		}
		if line != 0 && e.Line != line {
			continue
		}
		if basetypes.IsUnresolvedTarget(e.To) {
			continue
		}
		if calleeText != "" && callTargetMatches(e, calleeText) {
			return e.To
		}
		if fallback == "" {
			fallback = e.To
		}
	}
	return fallback
}

// callTargetMatches reports whether the text shape of a resolved call edge matches the callee_target
// recorded on the dataflow edge. Compares the trailing name of the resolved To with the unresolved
// target name used at extraction time. Used as a same-line tiebreaker when multiple calls exist on the
// same source line (e.g. `f(g())`).
func callTargetMatches(call *basetypes.Edge, calleeText string) bool {
	if call == nil || calleeText == "" {
		return false
	}
	// Extract symbol name from calleeText (unified format preferred)
	bare := basetypes.ParseUnifiedNodeID(calleeText).Name
	if bare == "" {
		bare = strings.TrimPrefix(calleeText, "UNRS::")
	}
	bare = strings.TrimPrefix(bare, "*.")
	if bare == "" {
		return false
	}

	// Extract trailing name from resolved To
	to := call.To
	tn := basetypes.ParseUnifiedNodeID(to)
	if tn.Name != "" {
		return tn.Name == bare
	}
	if i := strings.LastIndex(to, "::"); i >= 0 {
		to = to[i+2:]
	}
	if i := strings.LastIndex(to, "."); i >= 0 {
		to = to[i+1:]
	}
	return to == bare
}

// paramNodeAtPosition returns the ID of the parameter node attached to ownerID via EdgeParamOf
// with the recorded position.
func paramNodeAtPosition(g graph_store.Store, ownerID string, pos int) string {
	in := graph_store.ReadInEdgesOrZero(context.Background(), g, ownerID)
	wantName := paramNameAtPosition(graph_store.ReadNodeOrZero(context.Background(), g, ownerID), pos)
	for _, e := range in {
		if e.Kind != basetypes.EdgeParamOf {
			continue
		}
		n := graph_store.ReadNodeOrZero(context.Background(), g, e.From)
		if n == nil || n.Kind != basetypes.KindParam {
			continue
		}
		p, ok := intFromMeta(n.Meta, basetypes.MetaPosition)
		if (ok && p == pos) || (!ok && wantName != "" && n.Name == wantName) {
			return n.ID
		}
	}
	return ""
}

func paramNameAtPosition(owner *basetypes.Node, pos int) string {
	if owner == nil || owner.Meta == nil || pos < 0 {
		return ""
	}
	switch params := owner.Meta[basetypes.MetaParams].(type) {
	case []string:
		if pos < len(params) {
			return params[pos]
		}
	case []any:
		if pos < len(params) {
			name, _ := params[pos].(string)
			return name
		}
	}
	return ""
}

// argPositionFromMeta extracts the recorded argument position.
// Metadata round-trips may produce int or float64 depending on the source (extractor vs JSON
// deserialization), so both are accepted.
func argPositionFromMeta(m map[string]any) (int, bool) {
	if position, ok := intFromMeta(m, basetypes.MetaArgPosition); ok {
		return position, true
	}
	return intFromMeta(m, basetypes.MetaArgIndex)
}

func intFromMeta(m map[string]any, key string) (int, bool) {
	if m == nil {
		return 0, false
	}
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	}
	return 0, false
}
