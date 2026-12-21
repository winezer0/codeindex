package externalflow

import (
	"context"
	"sort"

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
	returnAliases  map[string]map[int][]string
	captures       map[string]map[string]bool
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
	var result []receiverStateMutation
	for _, invocation := range pass.stateInvocations {
		if invocation.Call == nil || invocation.Call.From == use.From {
			continue
		}
		contexts, err := pass.receiverExecutionContexts(ctx, use, invocation)
		if err != nil {
			return nil, err
		}
		var sources []string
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
	if use == nil || invocation.Call == nil || pass.policy.Execution == nil || pass.policy.ValuesMatchOwner == nil {
		return nil, nil
	}
	receivers := basetypes.CallReceiverValues(invocation.Call.Meta)
	if len(receivers) != 1 {
		return nil, nil
	}
	if pass.receiverExecution == nil {
		pass.receiverExecution = newReceiverExecutionIndex(pass.policy.Execution)
	}
	index := pass.receiverExecution
	sources := invocationSources(invocation)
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
	if basetypes.ToNodeFromID(value).NodeKind == basetypes.KindParam {
		return nil, nil
	}
	return []string{value}, nil
}

// stateValueAtCaller maps parameter and captured mutation inputs to their caller-visible values.
func stateValueAtCaller(site receiverExecutionSite, childOwner, value string, index *receiverExecutionIndex) ([]string, error) {
	if sources := receiverArgumentSources(site.call, value, index); len(sources) > 0 {
		return sources, nil
	}
	if index.captures[childOwner][value] || basetypes.ToNodeFromID(value).NodeKind != basetypes.KindParam {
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
		if basetypes.IsResolvedTarget(fact.CalleeTarget) && fact.CalleeTarget != call.To {
			continue
		}
		result = append(result, argument.From)
	}
	return uniqueReceiverValues(result)
}

// receiverContextMatchesObject checks the root receiver without weakening exact allocation identity.
func (pass *materializer) receiverContextMatchesObject(ctx context.Context, use *basetypes.Edge, receiver, object string) (bool, error) {
	if receiver == object {
		return true, nil
	}
	aliases, err := pass.returnedReceiverAliases(ctx, use, object)
	if err != nil {
		return false, err
	}
	for _, alias := range aliases {
		if alias == receiver {
			return true, nil
		}
	}
	bound, found, exact, err := pass.receiverObject(ctx, use, receiver)
	return found && exact && bound == object, err
}

// returnedReceiverAliases follows one exact call result to a parameter that the
// callee returns in the same slot, then maps that parameter to the actual input.
func (pass *materializer) returnedReceiverAliases(ctx context.Context, use *basetypes.Edge, value string) ([]string, error) {
	if use == nil || value == "" || pass.policy.Execution == nil || pass.policy.ValuesMatchOwner == nil {
		return nil, nil
	}
	if pass.receiverExecution == nil {
		pass.receiverExecution = newReceiverExecutionIndex(pass.policy.Execution)
	}
	index := pass.receiverExecution
	var aliases []string
	for _, binding := range index.returnsByValue[value] {
		fact := basetypes.DataflowFactFromEdge(binding)
		if binding.From == "" || fact.CallerCallable != use.From || !fact.HasReturnIndex || !receiverReturnBindingValid(binding) {
			continue
		}
		var site *basetypes.Edge
		for _, candidate := range index.callers[binding.From] {
			if candidate.call.From == use.From && candidate.call.To == binding.From && SameInvocation(candidate.call, binding) &&
				receiverExecutionCanAffectUse(candidate, use) {
				site = candidate.call
				break
			}
		}
		if site == nil {
			continue
		}
		for _, parameter := range index.returnAliases[binding.From][fact.ReturnIndex] {
			if err := pass.admit(use.From); err != nil {
				return nil, err
			}
			aliases = append(aliases, receiverArgumentSources(site, parameter, index)...)
		}
	}
	return uniqueReceiverValues(aliases), nil
}

// receiverReturnBindingValid accepts only a complete actual return occurrence.
func receiverReturnBindingValid(edge *basetypes.Edge) bool {
	fact := basetypes.DataflowFactFromEdge(edge)
	return edge != nil && edge.Kind == basetypes.EdgeReturnsTo && edge.From != "" && edge.To != "" &&
		fact.CallerCallable != "" && fact.CallSiteID != "" && fact.OccurrenceID != "" &&
		edge.SourceFile != "" && edge.Line > 0 && edge.SourceCol > 0 && fact.HasReturnIndex && fact.ReturnIndex >= 0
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

// newReceiverExecutionIndex indexes exact call occurrences, parameter bindings and captures once per materialization.
func newReceiverExecutionIndex(facts *ExecutionFacts) *receiverExecutionIndex {
	index := &receiverExecutionIndex{callers: map[string][]receiverExecutionSite{}, arguments: map[receiverExecutionKey][]*basetypes.Edge{},
		returnsByValue: map[string][]*basetypes.Edge{}, returnAliases: map[string]map[int][]string{}, captures: map[string]map[string]bool{}}
	if facts == nil {
		return index
	}
	spawned := make(map[receiverExecutionPosition]bool, len(facts.Spawns))
	for _, spawn := range facts.Spawns {
		if receiverExecutionEdgeValid(spawn, basetypes.EdgeSpawns) {
			spawned[receiverExecutionPosition{spawn.From, spawn.To, spawn.SourceFile, spawn.Line, spawn.SourceCol}] = true
		}
	}
	matchedSpawns := map[receiverExecutionPosition]bool{}
	for _, call := range facts.Calls {
		if !receiverExecutionEdgeValid(call, basetypes.EdgeCalls) {
			continue
		}
		position := receiverExecutionPosition{call.From, call.To, call.SourceFile, call.Line, call.SourceCol}
		isSpawned := spawned[position]
		matchedSpawns[position] = isSpawned
		index.callers[call.To] = append(index.callers[call.To], receiverExecutionSite{call: call, spawned: isSpawned})
	}
	for _, spawn := range facts.Spawns {
		if !receiverExecutionEdgeValid(spawn, basetypes.EdgeSpawns) {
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
		if !ok || basetypes.ToNodeFromID(argument.To).NodeKind != basetypes.KindParam || argument.Meta[basetypes.MetaCandidate] == true {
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
		if alias == nil || alias.Kind != basetypes.EdgeValueFlow || alias.From == "" || !basetypes.IsCallableNodeKind(basetypes.ToNodeFromID(alias.To).NodeKind) ||
			basetypes.ToNodeFromID(alias.From).NodeKind != basetypes.KindParam {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(alias)
		if !fact.HasReturnIndex {
			continue
		}
		if index.returnAliases[alias.To] == nil {
			index.returnAliases[alias.To] = map[int][]string{}
		}
		index.returnAliases[alias.To][fact.ReturnIndex] = append(index.returnAliases[alias.To][fact.ReturnIndex], alias.From)
	}
	for owner, slots := range index.returnAliases {
		for slot, values := range slots {
			index.returnAliases[owner][slot] = uniqueReceiverValues(values)
		}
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

// receiverExecutionEdgeValid accepts only concrete canonical execution targets.
func receiverExecutionEdgeValid(edge *basetypes.Edge, kind basetypes.EdgeKind) bool {
	if edge == nil || edge.Kind != kind || edge.From == "" || !basetypes.IsResolvedTarget(edge.To) || edge.Meta[basetypes.MetaCandidate] == true {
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
