// Package dataflow provides data-flow edge rewrite passes for the resolver phase.
package dataflow

import (
	"context"
	"errors"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/dataflow/externalflow"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/valueflow"
)

// LocationLimitResolver selects the caller's actual repository abstraction policy.
type LocationLimitResolver func(ownerID string) (valueflow.Limits, error)

// AsyncLimitResolver selects the caller repository's independent task binding budget.
type AsyncLimitResolver func(ownerID string) (int, error)

// MaterializationPolicy carries caller-owned limits for distinct value abstractions.
type MaterializationPolicy struct {
	LocationLimits LocationLimitResolver
	AsyncLimits    AsyncLimitResolver
	RecordBudget   func(*resolver.ValueBindingBudgetError) error
}

// handleValueBindingBudget records a local truncation while preserving fail-fast behavior without a recorder.
func handleValueBindingBudget(record func(*resolver.ValueBindingBudgetError) error, budget *resolver.ValueBindingBudgetError) (bool, error) {
	if record == nil {
		return false, budget
	}
	if budget.Diagnostic.Code == "" {
		budget.Diagnostic.Code = basetypes.GapValueBindingBudget
	}
	if budget.Diagnostic.Count <= 0 {
		budget.Diagnostic.Count = 1
	}
	if err := record(budget); err != nil {
		return false, err
	}
	budget.Recorded = true
	return true, nil
}

// valueBindingBudgetError creates a typed budget error with the existing graph gap code.
func valueBindingBudgetError(operation string, diagnostic basetypes.StageDiagnostic, limitName string, observed, limit int) *resolver.ValueBindingBudgetError {
	diagnostic.Code = basetypes.GapValueBindingBudget
	if diagnostic.Count <= 0 {
		diagnostic.Count = 1
	}
	return &resolver.ValueBindingBudgetError{Operation: operation, Diagnostic: diagnostic, LimitName: limitName, Observed: observed, Limit: limit}
}

// isRecordedValueBindingBudget reports whether the affected local unit already has a persisted gap marker.
func isRecordedValueBindingBudget(err error) bool {
	var budget *resolver.ValueBindingBudgetError
	return errors.As(err, &budget) && budget.Recorded
}

// MaterializeParams runs after the normal call resolver pass,
// promoting placeholder targets carried by EdgeArgOf and EdgeReturnsTo edges to concrete graph IDs.
//
// The Go dataflow extractor (see internal/parser/languages/go_dataflow.go) emits these edges with
// the callee side carrying a canonical unresolved target, identical to the promotion form known to the call resolver.
// After Resolver.ResolveAll runs, each placeholder side is rewritten to a real function/method node ID;
// this pass then:
//
//  1. EdgeArgOf — connects the now-resolved To (function/method node) with its incoming EdgeParamOf edges,
//     finds the parameter node at the recorded position (Meta[basetypes.MetaArgIndex]), and rewrites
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
func MaterializeParams(ctx context.Context, g graph_store.ContextGraphWriter) error {
	return MaterializeParamsWithLimits(ctx, g, nil)
}

// MaterializeParamsWithLimits uses the same rewrite authority with explicit caller-owned state limits.
func MaterializeParamsWithLimits(ctx context.Context, g graph_store.ContextGraphWriter, limits LocationLimitResolver) error {
	return MaterializeParamsWithPolicy(ctx, g, MaterializationPolicy{LocationLimits: limits})
}

// MaterializeParamsWithPolicy materializes actual call facts under independent bounded policies.
func MaterializeParamsWithPolicy(ctx context.Context, g graph_store.ContextGraphWriter, policy MaterializationPolicy) error {
	if err := MaterializeBindingsWithPolicy(ctx, g, policy); err != nil {
		return err
	}
	return MaterializeExternalCallsWithPolicy(ctx, g, policy)
}

// MaterializeBindingsWithPolicy completes actual parameter and return bindings before opaque effects.
func MaterializeBindingsWithPolicy(ctx context.Context, g graph_store.ContextGraphWriter, policy MaterializationPolicy) error {
	if g == nil {
		return nil
	}
	// Collect rewrites first to avoid modifying the graph during EdgesByKind iteration.
	var argEdges, retEdges []*basetypes.Edge
	argSeq, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeArgOf)
	if err != nil {
		return err
	}
	for e := range argSeq {
		argEdges = append(argEdges, e)
	}
	retSeq, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeReturnsTo)
	if err != nil {
		return err
	}
	for e := range retSeq {
		retEdges = append(retEdges, e)
	}
	parameterReader := newBindingParameterReader(g)
	conflicts, err := duplicateArgumentBindings(ctx, parameterReader, argEdges)
	if err != nil {
		return err
	}
	// Apply rewrites after iteration completes.
	for _, e := range argEdges {
		if conflicts[e] {
			continue
		}
		if err := rewriteArgOfWithReader(ctx, g, parameterReader, e); err != nil {
			return err
		}
	}
	for _, e := range retEdges {
		if err := rewriteReturnsTo(ctx, g, e); err != nil {
			return err
		}
	}
	if err := materializeContainerFactories(ctx, g, retEdges, argEdges, policy.LocationLimits, policy.RecordBudget); err != nil {
		return err
	}
	if err := materializeAsyncPayloads(ctx, g, retEdges, argEdges, policy.AsyncLimits, policy.RecordBudget); err != nil {
		return err
	}
	if err := materializeLocationArguments(ctx, g, policy.LocationLimits, policy.RecordBudget); err != nil {
		return err
	}
	return nil
}

// bindingParameterReader reuses parameter declarations only for one binding pass.
// The pass may retarget argument edges, but it does not mutate ParamOf edges or nodes.
type bindingParameterReader struct {
	graph_store.ContextGraphReader
	inEdges map[string][]*basetypes.Edge
	nodes   map[string]*basetypes.Node
}

func newBindingParameterReader(reader graph_store.ContextGraphReader) *bindingParameterReader {
	return &bindingParameterReader{
		ContextGraphReader: reader,
		inEdges:            make(map[string][]*basetypes.Edge),
		nodes:              make(map[string]*basetypes.Node),
	}
}

func (reader *bindingParameterReader) GetInEdgesContext(ctx context.Context, ownerID string) ([]*basetypes.Edge, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if edges, ok := reader.inEdges[ownerID]; ok {
		return edges, nil
	}
	incoming, err := graph_store.ReadInEdgesStrict(ctx, reader.ContextGraphReader, ownerID)
	if err != nil {
		return nil, err
	}
	parameters := make([]*basetypes.Edge, 0, len(incoming))
	for _, edge := range incoming {
		if edge == nil || edge.Kind == basetypes.EdgeParamOf {
			parameters = append(parameters, edge)
		}
	}
	reader.inEdges[ownerID] = parameters
	return parameters, nil
}

func (reader *bindingParameterReader) GetNodeContext(ctx context.Context, nodeID string) (*basetypes.Node, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if node, ok := reader.nodes[nodeID]; ok {
		return node, nil
	}
	node, err := graph_store.ReadNodeStrict(ctx, reader.ContextGraphReader, nodeID)
	if err != nil {
		return nil, err
	}
	reader.nodes[nodeID] = node
	return node, nil
}

type argumentCallSite struct {
	callee, file, caller string
	line, col            int
}

// duplicateArgumentBindings finds positional and named edges that bind one parameter at the same call.
func duplicateArgumentBindings(ctx context.Context, g graph_store.ContextGraphReader, edges []*basetypes.Edge) (map[*basetypes.Edge]bool, error) {
	groups := make(map[argumentCallSite][]*basetypes.Edge)
	for _, edge := range edges {
		if edge == nil || edge.Meta == nil || repoutils.IsUnresolvedTarget(edge.To) || basetypes.IsExternalEdge(edge) {
			continue
		}
		caller, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
		key := argumentCallSite{callee: edge.To, file: edge.SourceFile, caller: caller, line: edge.Line, col: edge.SourceCol}
		groups[key] = append(groups[key], edge)
	}
	conflicts := make(map[*basetypes.Edge]bool)
	for key, group := range groups {
		if len(group) < 2 {
			continue
		}
		candidates := make(map[*basetypes.Edge]string)
		roles := make(map[string]uint8)
		for _, edge := range group {
			position, ok := argPositionFromMeta(edge.Meta)
			if !ok {
				continue
			}
			name, _ := edge.Meta[basetypes.MetaArgumentName].(string)
			var target string
			var err error
			if name != "" {
				target, err = paramNodeByKeyword(ctx, g, key.callee, name)
			} else if basetypes.IsKnownParameterIndex(position) {
				target, err = positionalArgumentTarget(ctx, g, edge, position)
			}
			if err != nil {
				return nil, err
			}
			if target == "" {
				continue
			}
			candidates[edge] = target
			if name != "" {
				roles[target] |= 1
			} else {
				roles[target] |= 2
			}
		}
		for edge, target := range candidates {
			if roles[target] == 3 {
				conflicts[edge] = true
			}
		}
	}
	return conflicts, nil
}

// rewriteArgOf iterates over the incoming param_of edges of the resolved callee,
// and promotes the edge target from the function node to the parameter node at the recorded position.
// Edges already pointing to a parameter node remain unchanged.
func rewriteArgOf(ctx context.Context, g graph_store.ContextGraphWriter, e *basetypes.Edge) error {
	return rewriteArgOfWithReader(ctx, g, newBindingParameterReader(g), e)
}

func rewriteArgOfWithReader(ctx context.Context, g graph_store.ContextGraphWriter, reader graph_store.ContextGraphReader, e *basetypes.Edge) error {
	if e == nil || e.Meta == nil {
		return nil
	}
	pos, ok := argPositionFromMeta(e.Meta)
	if !ok {
		return nil
	}
	to := e.To
	target, err := graph_store.ReadNodeStrict(ctx, reader, to)
	if err != nil {
		return err
	}
	if target != nil && target.Kind == basetypes.KindParam {
		return nil
	}
	if repoutils.IsUnresolvedTarget(to) || basetypes.IsExternalEdge(e) {
		return nil
	}
	calleeID := to
	var paramID string
	if name, _ := e.Meta[basetypes.MetaArgumentName].(string); name != "" {
		paramID, err = paramNodeByKeyword(ctx, reader, calleeID, name)
	} else {
		paramID, err = positionalArgumentTarget(ctx, reader, e, pos)
	}
	if err != nil {
		return err
	}
	if paramID == "" {
		return nil
	}
	reindex, changed := graph_store.PrepareRetargetEdge(e, paramID)
	if !changed {
		return nil
	}
	reindex.Edge.Meta[basetypes.MetaCalleeTarget] = calleeID
	if err := g.ReindexEdgesContext(ctx, []graph_store.EdgeReindex{reindex}); err != nil {
		return err
	}
	*e = *reindex.Edge
	return nil
}

// paramNodeByKeyword accepts only explicit keyword-capable declaration evidence.
func paramNodeByKeyword(ctx context.Context, g graph_store.ContextGraphReader, ownerID, name string) (string, error) {
	in, err := graph_store.ReadInEdgesStrict(ctx, g, ownerID)
	if err != nil {
		return "", err
	}
	var found string
	for _, edge := range in {
		if edge.Kind != basetypes.EdgeParamOf {
			continue
		}
		node, err := graph_store.ReadNodeStrict(ctx, g, edge.From)
		if err != nil {
			return "", err
		}
		if node == nil || node.Kind != basetypes.KindParam || node.Name != name {
			continue
		}
		kind, _ := node.Meta[basetypes.MetaParameterKind].(string)
		if kind != basetypes.ParameterPositionalOrKeyword && kind != basetypes.ParameterKeywordOnly {
			continue
		}
		if found != "" && found != node.ID {
			return "", nil
		}
		found = node.ID
	}
	return found, nil
}

// rewriteReturnsTo promotes the placeholder From by connecting the resolved EdgeCalls edge
// from the same caller and line.
func rewriteReturnsTo(ctx context.Context, g graph_store.ContextGraphWriter, e *basetypes.Edge) error {
	if e == nil || e.Meta == nil || isCallbackInvocation(e) {
		return nil
	}
	_, markedCallResult := e.Meta[basetypes.MetaReturnsToCall]
	calleeText, _ := e.Meta[basetypes.MetaCalleeTarget].(string)
	if !markedCallResult && strings.TrimSpace(calleeText) == "" {
		return nil
	}
	callerID := e.From
	if caller, ok := e.Meta[basetypes.MetaCallerCallable].(string); ok && caller != "" {
		callerID = caller
	}
	resolvedCallee, err := findCallTarget(ctx, g, callerID, e, calleeText)
	if err != nil {
		return err
	}
	if resolvedCallee == "" {
		return nil
	}
	oldKey := basetypes.EdgeKeyOf(e)
	replacement := *e
	replacement.SetSourceID(resolvedCallee)
	var readErr error
	replacement.Origin = basetypes.ReturnBindingOrigin(&replacement, func(id string) bool {
		if _, err := basetypes.ParseNativeID(id); err != nil {
			return basetypes.IsResolvedTarget(id)
		}
		node, err := graph_store.ReadNodeStrict(ctx, g, id)
		if err != nil {
			readErr = err
		}
		return node != nil && node.ID == id
	})
	if readErr != nil {
		return readErr
	}
	if err := inheritCallableCreator(ctx, g, &replacement, resolvedCallee); err != nil {
		return err
	}
	if err := materializeLocalCaptureInvocation(ctx, g, &replacement); err != nil {
		return err
	}
	if _, err := g.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{
		Replacements: []basetypes.EdgeReplacement{{OldKey: oldKey, New: &replacement}},
	}); err != nil {
		return err
	}
	*e = replacement
	return nil
}

// findCallTarget returns the resolved call target matching the returns_to callsite.
// Exact source columns take precedence; legacy calls with unknown columns are a fallback.
func findCallTarget(ctx context.Context, g graph_store.ContextReader, callerID string, returns *basetypes.Edge, calleeText string) (string, error) {
	if returns == nil {
		return "", nil
	}
	line, _ := intFromMeta(returns.Meta, basetypes.MetaCallLine)
	if line == 0 {
		line = returns.Line
	}
	out, err := graph_store.ReadOutEdgesStrict(ctx, g, callerID)
	if err != nil {
		return "", err
	}
	var invocationMatches, exact, legacy []*basetypes.Edge
	identityComplete := returnHasInvocationIdentity(returns, callerID)
	for _, e := range out {
		if e.Kind != basetypes.EdgeCalls || isCallbackInvocation(e) {
			continue
		}
		if line != 0 && e.Line != line {
			continue
		}
		if returns.SourceFile != "" && e.SourceFile != "" && basetypes.NormalizePhysicalPath(returns.SourceFile) != basetypes.NormalizePhysicalPath(e.SourceFile) {
			continue
		}
		if e.HasUnresolvedTarget() || repoutils.IsUnresolvedTarget(e.To) {
			continue
		}
		if externalflow.SameInvocation(e, returns) {
			invocationMatches = append(invocationMatches, e)
			continue
		}
		if identityComplete {
			continue
		}
		if returns.SourceCol > 0 && e.SourceCol == returns.SourceCol {
			exact = append(exact, e)
		} else if e.SourceCol == 0 {
			legacy = append(legacy, e)
		}
	}
	if identityComplete {
		return uniqueCallTarget(invocationMatches, calleeText), nil
	}
	if len(exact) > 0 {
		return uniqueCallTarget(exact, calleeText), nil
	}
	return uniqueCallTarget(legacy, calleeText), nil
}

// returnHasInvocationIdentity prevents a nearby nested call from standing in
// for a call whose source occurrence is already known exactly.
func returnHasInvocationIdentity(returns *basetypes.Edge, callerID string) bool {
	if returns == nil || callerID == "" || returns.SourceFile == "" || returns.Line <= 0 || returns.SourceCol <= 0 {
		return false
	}
	caller, _ := returns.Meta[basetypes.MetaCallerCallable].(string)
	callSite, _ := returns.Meta[basetypes.MetaCallSiteID].(string)
	occurrence, _ := returns.Meta[basetypes.MetaOccurrenceID].(string)
	return caller == callerID && callSite != "" && occurrence != ""
}

// isCallbackInvocation distinguishes projected callback execution from its registering source call.
func isCallbackInvocation(edge *basetypes.Edge) bool {
	return edge.Meta[basetypes.MetaAsyncCallbackInvocation] == true ||
		edge.Meta[basetypes.MetaOpaqueCallbackInvocation] == true
}

func uniqueCallTarget(calls []*basetypes.Edge, calleeText string) string {
	if len(calls) == 0 {
		return ""
	}
	if len(calls) == 1 {
		return calls[0].To
	}
	match := ""
	for _, call := range calls {
		if !callTargetMatches(call, calleeText) {
			continue
		}
		if match != "" && match != call.To {
			return ""
		}
		match = call.To
	}
	return match
}

// callTargetMatches reports whether the text shape of a resolved call edge matches the callee_target
// recorded on the dataflow edge. Compares the trailing name of the resolved To with the unresolved
// target name used at extraction time. Used as a same-line tiebreaker when multiple calls exist on the
// same source line (e.g. `f(g())`).
func callTargetMatches(call *basetypes.Edge, calleeText string) bool {
	if call == nil || calleeText == "" {
		return false
	}
	if call.To == calleeText {
		return true
	}
	// Extract symbol name from calleeText (unified format preferred)
	bare := basetypes.ToNodeFromID(calleeText).Name
	if bare == "" {
		return false
	}
	bare = strings.TrimPrefix(bare, "*.")
	if bare == "" {
		return false
	}
	// Extract trailing name from resolved To
	to := call.To
	tn := basetypes.ToNodeFromID(to)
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
func paramNodeAtPosition(ctx context.Context, g graph_store.ContextGraphReader, ownerID string, pos int) (string, error) {
	in, err := graph_store.ReadInEdgesStrict(ctx, g, ownerID)
	if err != nil {
		return "", err
	}
	owner, err := graph_store.ReadNodeStrict(ctx, g, ownerID)
	if err != nil {
		return "", err
	}
	wantName := paramNameAtPosition(owner, pos)
	selected := ""
	for _, e := range in {
		if e.Kind != basetypes.EdgeParamOf {
			continue
		}
		n, err := graph_store.ReadNodeStrict(ctx, g, e.From)
		if err != nil {
			return "", err
		}
		if n == nil || n.Kind != basetypes.KindParam {
			continue
		}
		p, ok := intFromMeta(n.Meta, basetypes.MetaPosition)
		kind, _ := n.Meta[basetypes.MetaParameterKind].(string)
		if kind == basetypes.ParameterKeywordOnly || kind == basetypes.ParameterVarKeyword || kind == basetypes.ParameterReceiver {
			continue
		}
		if (ok && p == pos) || (!ok && wantName != "" && n.Name == wantName) {
			if selected != "" && selected != n.ID {
				return "", nil
			}
			selected = n.ID
		}
	}
	return selected, nil
}
func paramNameAtPosition(owner *basetypes.Node, pos int) string {
	if owner == nil || owner.Meta == nil || !basetypes.IsKnownParameterIndex(pos) {
		return ""
	}
	index := basetypes.ZeroBasedParameterIndexFromParameterIndex(pos)
	switch params := owner.Meta[basetypes.MetaParams].(type) {
	case []string:
		if index < len(params) {
			return params[index]
		}
	case []any:
		if index < len(params) {
			name, _ := params[index].(string)
			return name
		}
	}
	return ""
}

// argPositionFromMeta extracts the recorded argument position.
// Metadata round-trips may produce int or float64 depending on the source (extractor vs JSON
// deserialization), so both are accepted.
func argPositionFromMeta(m map[string]any) (int, bool) {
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
