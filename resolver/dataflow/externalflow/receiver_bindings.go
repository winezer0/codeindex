package externalflow

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

type receiverBindingKey struct{ owner, value string }

type receiverBindingIndex struct {
	targets map[receiverBindingKey][]*basetypes.Node
	objects map[receiverBindingKey][]string
}

// receiverBindingFacts indexes parser-owned reference evidence for this materialization only.
func (pass *materializer) receiverBindingFacts(ctx context.Context, use *basetypes.Edge) (*receiverBindingIndex, error) {
	if index := pass.receiverBindings[use.SourceFile]; index != nil {
		return index, nil
	}
	nodes, ok := pass.files[use.SourceFile]
	if !ok {
		var err error
		nodes, err = pass.graph.GetFileNodesContext(ctx, use.SourceFile)
		if err != nil {
			return nil, err
		}
		if pass.files == nil {
			pass.files = map[string][]*basetypes.Node{}
		}
		pass.files[use.SourceFile] = nodes
	}
	index := &receiverBindingIndex{targets: map[receiverBindingKey][]*basetypes.Node{}, objects: map[receiverBindingKey][]string{}}
	for _, node := range nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if node.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessBind {
			continue
		}
		owner, _ := node.Meta[basetypes.MetaCallerCallable].(string)
		target, _ := node.Meta[basetypes.MetaValueBindingTarget].(string)
		object, _ := node.Meta[basetypes.MetaMemoryLocation].(string)
		if owner == "" || target == "" || object == "" {
			continue
		}
		if err := pass.admit(owner); err != nil {
			return nil, err
		}
		key := receiverBindingKey{owner, target}
		index.targets[key] = append(index.targets[key], node)
		for _, possible := range append([]string{object}, basetypes.ValuePossibleObjects(node.Meta)...) {
			key := receiverBindingKey{owner, possible}
			index.objects[key] = append(index.objects[key], target)
		}
	}
	if pass.receiverBindings == nil {
		pass.receiverBindings = map[string]*receiverBindingIndex{}
	}
	pass.receiverBindings[use.SourceFile] = index
	return index, nil
}

// receiverObject admits one exact reference binding, never the last source-ordered alternative.
// Reaching versions and allocation identities stay distinct. Ambiguous or loop bindings
// must not upgrade a conservative result (TestBoundDefaultReceiverState).
func (pass *materializer) receiverObject(ctx context.Context, use *basetypes.Edge, value string) (string, bool, bool, error) {
	index, err := pass.receiverBindingFacts(ctx, use)
	if err != nil {
		return "", false, false, err
	}
	var selected *basetypes.Node
	for _, node := range index.targets[receiverBindingKey{use.From, value}] {
		if err := pass.admit(use.From); err != nil {
			return "", false, false, err
		}
		if node.StartLine > 0 && node.StartCol > 0 && use.Line > 0 && use.SourceCol > 0 &&
			!beforePosition(node.StartLine, node.StartCol, use.Line, use.SourceCol) && node.Meta[basetypes.MetaLoopDepth] == nil {
			continue
		}
		if selected != nil || node.Kind != basetypes.KindLocal || node.FilePath != use.SourceFile ||
			node.StartLine <= 0 || node.StartCol <= 0 || use.Line <= 0 || use.SourceCol <= 0 ||
			node.EndLine <= 0 || node.EndCol <= 0 || !beforePosition(node.EndLine, node.EndCol, use.Line, use.SourceCol) ||
			node.Meta[basetypes.MetaLoopDepth] != nil || node.Meta[basetypes.MetaCandidate] == true ||
			node.Meta[basetypes.MetaValueProof] == basetypes.ValueProofCandidate || node.Meta[basetypes.MetaValueAssumption] != nil ||
			len(basetypes.ValuePossibleObjects(node.Meta)) > 1 {
			return "", true, false, nil
		}
		selected = node
	}
	if selected == nil {
		return "", false, false, nil
	}
	object, _ := selected.Meta[basetypes.MetaMemoryLocation].(string)
	if pass.policy.ValuesMatchOwner != nil {
		valid, err := pass.policy.ValuesMatchOwner(ctx, use.From, []string{selected.ID, value, object})
		if err != nil || !valid {
			return "", true, false, err
		}
	}
	return object, true, true, nil
}

// receiverObjectCalls includes lexical aliases when checking mutations of an allocation.
// Even uncertain alias bindings retain possible mutations; they cannot prove default state.
func (pass *materializer) receiverObjectCalls(ctx context.Context, use *basetypes.Edge, object string) ([]Invocation, error) {
	index, err := pass.receiverBindingFacts(ctx, use)
	if err != nil {
		return nil, err
	}
	calls := append([]Invocation(nil), pass.stateReceivers[object]...)
	seen := map[*basetypes.Edge]bool{}
	for _, call := range calls {
		seen[call.Call] = true
	}
	for _, target := range index.objects[receiverBindingKey{use.From, object}] {
		for _, call := range pass.stateReceivers[target] {
			if seen[call.Call] || call.Call.From != use.From || call.Call.SourceFile != use.SourceFile {
				continue
			}
			if err := pass.admit(use.From); err != nil {
				return nil, err
			}
			bound, found, exact, err := pass.receiverObject(ctx, call.Call, target)
			if err != nil {
				return nil, err
			}
			if found && (!exact || bound == object) {
				seen[call.Call] = true
				calls = append(calls, call)
			}
		}
	}
	return calls, nil
}
