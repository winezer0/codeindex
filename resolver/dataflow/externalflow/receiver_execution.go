package externalflow

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type receiverStateMutation struct {
	invocation Invocation
	sources    []string
	crossOwner bool
}

type receiverExecutionKey struct {
	owner, file, site, occurrence string
	line, column                  int
}

type receiverExecutionPosition struct {
	owner, target, file string
	line, column        int
}

type receiverExecutionSite struct {
	call    *basetypes.Edge
	spawned bool
}

type receiverExecutionIndex struct {
	callers        map[string][]receiverExecutionSite
	arguments      map[receiverExecutionKey][]*basetypes.Edge
	returnsByValue map[string][]*basetypes.Edge
	returnAliases  map[string]map[int][]*basetypes.Edge
	captures       map[string]map[string]bool
	nodes          map[string]*basetypes.Node
}

type receiverExecutionContext struct {
	receiver string
	sources  []string
	rootCall *basetypes.Edge
	spawned  bool
}

// receiverStateMutations combines same-owner receiver aliases with invoked cross-owner mutation facts.
func (pass *materializer) receiverStateMutations(ctx context.Context, use *basetypes.Edge, object string) ([]receiverStateMutation, error) {
	direct, err := pass.receiverObjectCalls(ctx, use, object)
	if err != nil {
		return nil, err
	}
	mutations := make(map[string]*receiverStateMutation, len(direct))
	for _, invocation := range direct {
		if invocation.Call == nil || invocation.Call.From != use.From {
			continue
		}
		key := basetypes.StableEdgeSignature(invocation.Call)
		mutations[key] = &receiverStateMutation{invocation: invocation, sources: invocationSources(invocation)}
	}
	cross, err := pass.crossOwnerReceiverMutations(ctx, use, object)
	if err != nil {
		return nil, err
	}
	for _, mutation := range cross {
		key := basetypes.StableEdgeSignature(mutation.invocation.Call)
		if existing := mutations[key]; existing != nil {
			existing.sources = uniqueReceiverValues(append(existing.sources, mutation.sources...))
			continue
		}
		mutations[key] = &mutation
	}
	result := make([]receiverStateMutation, 0, len(mutations))
	for _, mutation := range mutations {
		result = append(result, *mutation)
	}
	sort.Slice(result, func(i, j int) bool {
		return basetypes.StableEdgeSignature(result[i].invocation.Call) < basetypes.StableEdgeSignature(result[j].invocation.Call)
	})
	return result, nil
}

// crossOwnerReceiverMutations keeps only mutations whose actual invocation context binds the same receiver.
func (pass *materializer) crossOwnerReceiverMutations(ctx context.Context, use *basetypes.Edge, object string) ([]receiverStateMutation, error) {
	return pass.receiverMutationsAcrossOwners(ctx, use, object, nil)
}

type receiverMutationSources func(context.Context, Invocation) ([]string, error)

// receiverMutationsAcrossOwners maps selected mutation inputs through the shared actual execution index.
func (pass *materializer) receiverMutationsAcrossOwners(ctx context.Context, use *basetypes.Edge, object string, selectSources receiverMutationSources) ([]receiverStateMutation, error) {
	if use == nil || pass.policy.Execution == nil || pass.policy.ValuesMatchOwner == nil {
		return nil, nil
	}
	var result []receiverStateMutation
	for _, invocation := range pass.stateInvocations {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if invocation.Call == nil || invocation.Call.From == use.From || len(basetypes.CallReceiverValues(invocation.Call.Meta)) != 1 {
			continue
		}
		sources := invocationSources(invocation)
		if selectSources != nil {
			var err error
			sources, err = selectSources(ctx, invocation)
			if err != nil {
				return nil, err
			}
			if len(sources) == 0 {
				continue
			}
		}
		contexts, err := pass.receiverExecutionContextsForSources(ctx, use, invocation, sources)
		if err != nil {
			return nil, err
		}
		sources = nil
		matched := false
		for _, execution := range contexts {
			same, err := pass.receiverContextMatchesObject(ctx, use, execution.receiver, object)
			if err != nil {
				return nil, err
			}
			if !same {
				continue
			}
			matched = true
			sources = append(sources, execution.sources...)
		}
		if matched {
			if err := pass.admit(use.From); err != nil {
				return nil, err
			}
			result = append(result, receiverStateMutation{invocation: invocation, sources: uniqueReceiverValues(sources), crossOwner: true})
		}
	}
	return result, nil
}

// receiverExecutionContexts walks exact local calls, captured closures and spawned closures back to the use owner.
func (pass *materializer) receiverExecutionContexts(ctx context.Context, use *basetypes.Edge, invocation Invocation) ([]receiverExecutionContext, error) {
	return pass.receiverExecutionContextsForSources(ctx, use, invocation, invocationSources(invocation))
}

// receiverExecutionContextsForSources preserves content-port selection while mapping actual invocation inputs.
func (pass *materializer) receiverExecutionContextsForSources(ctx context.Context, use *basetypes.Edge, invocation Invocation, sources []string) ([]receiverExecutionContext, error) {
	if use == nil || invocation.Call == nil || pass.policy.Execution == nil || pass.policy.ValuesMatchOwner == nil {
		return nil, nil
	}
	receivers := basetypes.CallReceiverValues(invocation.Call.Meta)
	if len(receivers) != 1 {
		return nil, nil
	}
	index, err := pass.executionIndex(ctx)
	if err != nil {
		return nil, err
	}
	var result []receiverExecutionContext
	var walk func(string, string, []string, map[string]bool, *basetypes.Edge, bool) error
	walk = func(owner, receiver string, values []string, seen map[string]bool, rootCall *basetypes.Edge, spawned bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if owner == use.From {
			if rootCall != nil {
				result = append(result, receiverExecutionContext{receiver: receiver, sources: values, rootCall: rootCall, spawned: spawned})
			}
			return nil
		}
		if seen[owner] {
			return nil
		}
		seen[owner] = true
		defer delete(seen, owner)
		for _, site := range index.callers[owner] {
			if err := pass.admit(use.From); err != nil {
				return err
			}
			parent := site.call.From
			if parent == "" || seen[parent] {
				continue
			}
			receivers, sources, valid, err := pass.receiverValuesAtCaller(ctx, use.From, owner, site, receiver, values, index)
			if err != nil {
				return err
			}
			if !valid {
				continue
			}
			nextRoot, nextSpawned := rootCall, spawned
			if parent == use.From {
				if !receiverExecutionCanAffectUse(site, use) {
					continue
				}
				nextRoot, nextSpawned = site.call, site.spawned
			}
			for _, parentReceiver := range receivers {
				if err := walk(parent, parentReceiver, sources, seen, nextRoot, nextSpawned); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(invocation.Call.From, receivers[0], sources, map[string]bool{}, nil, false); err != nil {
		return nil, err
	}
	return result, nil
}

// receiverValuesAtCaller maps callee parameters to actual arguments while preserving closure captures.
func (pass *materializer) receiverValuesAtCaller(ctx context.Context, rootOwner, childOwner string, site receiverExecutionSite, receiver string, sources []string, index *receiverExecutionIndex) ([]string, []string, bool, error) {
	receivers, err := receiverValueAtCaller(site, childOwner, receiver, index)
	if err != nil || len(receivers) == 0 {
		return nil, nil, false, err
	}
	mappedSources := make([]string, 0, len(sources))
	for _, source := range sources {
		values, err := stateValueAtCaller(site, childOwner, source, index)
		if err != nil {
			return nil, nil, false, err
		}
		mappedSources = append(mappedSources, values...)
	}
	mappedSources = uniqueReceiverValues(mappedSources)
	validation := []string{rootOwner, site.call.From, childOwner, receiver}
	validation = append(validation, receivers...)
	validation = append(validation, sources...)
	validation = append(validation, mappedSources...)
	valid, err := pass.policy.ValuesMatchOwner(ctx, rootOwner, validation)
	return uniqueReceiverValues(receivers), mappedSources, valid, err
}

// receiverValueAtCaller maps a mutation receiver only through an actual call argument or a recorded capture.
func receiverValueAtCaller(site receiverExecutionSite, childOwner, value string, index *receiverExecutionIndex) ([]string, error) {
	if sources := receiverArgumentSources(site.call, value, index); len(sources) > 0 {
		return sources, nil
	}
	if index.captures[childOwner][value] {
		return []string{value}, nil
	}
	if index.nodeKind(value) == basetypes.KindParam {
		return nil, nil
	}
	return []string{value}, nil
}

// stateValueAtCaller maps parameter and captured mutation inputs to their caller-visible values.
func stateValueAtCaller(site receiverExecutionSite, childOwner, value string, index *receiverExecutionIndex) ([]string, error) {
	if sources := receiverArgumentSources(site.call, value, index); len(sources) > 0 {
		return sources, nil
	}
	if index.captures[childOwner][value] || index.nodeKind(value) != basetypes.KindParam {
		return []string{value}, nil
	}
	return nil, nil
}

// receiverArgumentSources selects only parameter bindings from the same actual call occurrence.
func receiverArgumentSources(call *basetypes.Edge, parameter string, index *receiverExecutionIndex) []string {
	if call == nil || index == nil {
		return nil
	}
	key, ok := receiverCallKey(call)
	if !ok {
		return nil
	}
	var result []string
	for _, argument := range index.arguments[key] {
		if argument.To != parameter || argument.Meta[basetypes.MetaCandidate] == true || !SameInvocation(call, argument) {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(argument)
		if !fact.HasArgIndex || fact.ArgIndex <= 0 {
			continue
		}
		if basetypes.IsCallableNodeKind(index.nodeKind(fact.CalleeTarget)) && fact.CalleeTarget != call.To {
			continue
		}
		result = append(result, argument.From)
	}
	return uniqueReceiverValues(result)
}

// receiverContextMatchesObject admits possible aliases only for mutation dependencies and default-state invalidation.
func (pass *materializer) receiverContextMatchesObject(ctx context.Context, use *basetypes.Edge, receiver, object string) (bool, error) {
	if receiver == object {
		return true, nil
	}
	left, err := pass.receiverAliasValues(ctx, use, receiver)
	if err != nil {
		return false, err
	}
	right, err := pass.receiverAliasValues(ctx, use, object)
	if err != nil {
		return false, err
	}
	for _, a := range left {
		for _, b := range right {
			if a == b {
				return true, nil
			}
		}
	}
	return false, nil
}

// receiverExecutionCanAffectUse excludes only a known later synchronous invocation.
func receiverExecutionCanAffectUse(site receiverExecutionSite, use *basetypes.Edge) bool {
	call := site.call
	if call == nil || use == nil {
		return false
	}
	if call.SourceFile == "" || use.SourceFile == "" || call.SourceFile != use.SourceFile || call.Line <= 0 || call.SourceCol <= 0 || use.Line <= 0 || use.SourceCol <= 0 {
		return true
	}
	if beforePosition(call.Line, call.SourceCol, use.Line, use.SourceCol) {
		return true
	}
	return call.Meta[basetypes.MetaLoopDepth] != nil || use.Meta[basetypes.MetaLoopDepth] != nil
}

// executionIndex loads declarations required by the materialized execution facts.
func (pass *materializer) executionIndex(ctx context.Context) (*receiverExecutionIndex, error) {
	if pass.receiverExecution != nil {
		return pass.receiverExecution, nil
	}
	facts := pass.policy.Execution
	ids := make(map[string]struct{})
	add := func(id string) {
		if id != "" {
			ids[id] = struct{}{}
		}
	}
	for _, edges := range [][]*basetypes.Edge{facts.Calls, facts.Spawns, facts.Arguments, facts.Captures, facts.ReturnAliases} {
		for _, edge := range edges {
			if edge == nil {
				continue
			}
			add(edge.To)
			if edge.Kind == basetypes.EdgeArgOf || edge.Kind == basetypes.EdgeValueFlow {
				add(edge.From)
				add(basetypes.DataflowFactFromEdge(edge).CalleeTarget)
			}
		}
	}
	for _, invocation := range pass.stateInvocations {
		if invocation.Call == nil {
			continue
		}
		for _, value := range basetypes.CallReceiverValues(invocation.Call.Meta) {
			add(value)
		}
		for _, value := range invocationSources(invocation) {
			add(value)
		}
	}
	keys := make([]string, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	nodes, err := graph_store.ReadNodesByIDsStrict(ctx, pass.graph, keys)
	if err != nil {
		return nil, err
	}
	pass.receiverExecution = newReceiverExecutionIndex(facts, nodes)
	return pass.receiverExecution, nil
}

// nodeKind uses stored facts for native IDs and recognizes historical fixture references.
func (index *receiverExecutionIndex) nodeKind(id string) basetypes.NodeKind {
	if node := index.nodes[id]; node != nil {
		return node.Kind
	}
	return basetypes.ToNodeFromID(id).NodeKind
}

// newReceiverExecutionIndex indexes exact call occurrences, parameter bindings and captures once per materialization.
func newReceiverExecutionIndex(facts *ExecutionFacts, nodes map[string]*basetypes.Node) *receiverExecutionIndex {
	index := &receiverExecutionIndex{callers: map[string][]receiverExecutionSite{}, arguments: map[receiverExecutionKey][]*basetypes.Edge{},
		returnsByValue: map[string][]*basetypes.Edge{}, returnAliases: map[string]map[int][]*basetypes.Edge{}, captures: map[string]map[string]bool{}, nodes: nodes}
	if facts == nil {
		return index
	}
	spawned := make(map[receiverExecutionPosition]bool, len(facts.Spawns))
	for _, spawn := range facts.Spawns {
		if index.executionEdgeValid(spawn, basetypes.EdgeSpawns) {
			spawned[receiverExecutionPosition{spawn.From, spawn.To, spawn.SourceFile, spawn.Line, spawn.SourceCol}] = true
		}
	}
	matchedSpawns := map[receiverExecutionPosition]bool{}
	for _, call := range facts.Calls {
		if !index.executionEdgeValid(call, basetypes.EdgeCalls) {
			continue
		}
		position := receiverExecutionPosition{call.From, call.To, call.SourceFile, call.Line, call.SourceCol}
		isSpawned := spawned[position]
		matchedSpawns[position] = isSpawned
		index.callers[call.To] = append(index.callers[call.To], receiverExecutionSite{call: call, spawned: isSpawned})
	}
	for _, spawn := range facts.Spawns {
		if !index.executionEdgeValid(spawn, basetypes.EdgeSpawns) {
			continue
		}
		position := receiverExecutionPosition{spawn.From, spawn.To, spawn.SourceFile, spawn.Line, spawn.SourceCol}
		if matchedSpawns[position] {
			continue
		}
		index.callers[spawn.To] = append(index.callers[spawn.To], receiverExecutionSite{call: spawn, spawned: true})
	}
	for _, argument := range facts.Arguments {
		key, ok := receiverArgumentKey(argument)
		if !ok || index.nodeKind(argument.To) != basetypes.KindParam || argument.Meta[basetypes.MetaCandidate] == true {
			continue
		}
		index.arguments[key] = append(index.arguments[key], argument)
	}
	for _, binding := range facts.Returns {
		if binding == nil || binding.Kind != basetypes.EdgeReturnsTo || binding.To == "" || binding.From == "" ||
			binding.Meta[basetypes.MetaReturnsToCall] != true || !receiverReturnBindingValid(binding) {
			continue
		}
		index.returnsByValue[binding.To] = append(index.returnsByValue[binding.To], binding)
	}
	for _, alias := range facts.ReturnAliases {
		if alias == nil || alias.Kind != basetypes.EdgeValueFlow || alias.From == "" || !basetypes.IsCallableNodeKind(index.nodeKind(alias.To)) {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(alias)
		if !fact.HasReturnIndex {
			continue
		}
		if index.returnAliases[alias.To] == nil {
			index.returnAliases[alias.To] = map[int][]*basetypes.Edge{}
		}
		index.returnAliases[alias.To][fact.ReturnIndex] = append(index.returnAliases[alias.To][fact.ReturnIndex], alias)
	}
	for _, capture := range facts.Captures {
		if capture == nil || capture.Kind != basetypes.EdgeCaptures || capture.From == "" || capture.To == "" {
			continue
		}
		if index.captures[capture.From] == nil {
			index.captures[capture.From] = map[string]bool{}
		}
		index.captures[capture.From][capture.To] = true
	}
	for target := range index.callers {
		sort.Slice(index.callers[target], func(i, j int) bool {
			return basetypes.StableEdgeSignature(index.callers[target][i].call) < basetypes.StableEdgeSignature(index.callers[target][j].call)
		})
	}
	return index
}

// executionEdgeValid accepts only concrete canonical execution targets.
func (index *receiverExecutionIndex) executionEdgeValid(edge *basetypes.Edge, kind basetypes.EdgeKind) bool {
	if edge == nil || edge.Kind != kind || edge.From == "" || edge.HasUnresolvedTarget() ||
		!basetypes.IsCallableNodeKind(index.nodeKind(edge.To)) || basetypes.IsCandidateNode(index.nodes[edge.To]) || edge.Meta[basetypes.MetaCandidate] == true {
		return false
	}
	if kind == basetypes.EdgeCalls {
		// Exact local call occurrences can carry an unresolved resolver state. They
		// may constrain opaque candidate dependencies, but never upgrade value proof.
		if _, ok := receiverCallKey(edge); !ok {
			return false
		}
	}
	return edge.SourceFile != "" && edge.SourceCol > 0
}

// receiverCallKey extracts complete invocation identity from an actual call edge.
func receiverCallKey(edge *basetypes.Edge) (receiverExecutionKey, bool) {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return receiverExecutionKey{}, false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if edge.From == "" || edge.SourceFile == "" || edge.Line <= 0 || edge.SourceCol <= 0 || fact.CallSiteID == "" || fact.OccurrenceID == "" {
		return receiverExecutionKey{}, false
	}
	return receiverExecutionKey{owner: edge.From, file: edge.SourceFile, site: fact.CallSiteID, occurrence: fact.OccurrenceID, line: edge.Line, column: edge.SourceCol}, true
}

// receiverArgumentKey extracts the caller-owned identity of an argument binding.
func receiverArgumentKey(edge *basetypes.Edge) (receiverExecutionKey, bool) {
	if edge == nil || edge.Kind != basetypes.EdgeArgOf {
		return receiverExecutionKey{}, false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if fact.CallerCallable == "" || edge.SourceFile == "" || edge.Line <= 0 || edge.SourceCol <= 0 || fact.CallSiteID == "" || fact.OccurrenceID == "" {
		return receiverExecutionKey{}, false
	}
	return receiverExecutionKey{owner: fact.CallerCallable, file: edge.SourceFile, site: fact.CallSiteID, occurrence: fact.OccurrenceID, line: edge.Line, column: edge.SourceCol}, true
}

// invocationSources returns the values actually passed to one mutation call.
func invocationSources(invocation Invocation) []string {
	var result []string
	for _, argument := range invocation.Arguments {
		if argument != nil && argument.Kind == basetypes.EdgeArgOf && argument.From != "" {
			result = append(result, argument.From)
		}
	}
	return uniqueReceiverValues(result)
}

// uniqueReceiverValues retains stable order while removing duplicate source identities.
func uniqueReceiverValues(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}
