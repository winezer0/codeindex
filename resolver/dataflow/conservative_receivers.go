package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/resolver/dataflow/externalflow"
	"github.com/winezer0/parser/basetypes"
)

type conservativeReceiver struct{ owner, value string }

// indexConservativeReceivers groups actual receiver occurrences without merging object identities.
func indexConservativeReceivers(calls []conservativeInvocation) map[conservativeReceiver][]conservativeInvocation {
	index := map[conservativeReceiver][]conservativeInvocation{}
	for _, call := range calls {
		for _, receiver := range basetypes.CallReceiverValues(call.call.Meta) {
			key := conservativeReceiver{call.call.From, receiver}
			index[key] = append(index[key], call)
		}
	}
	return index
}

// addReceiverHistory retains possible state changes from earlier opaque calls on the same lexical object.
func (pass *conservativeCalls) addReceiverHistory(ctx context.Context, current conservativeInvocation, result *basetypes.Edge) error {
	for _, receiver := range basetypes.CallReceiverValues(current.call.Meta) {
		key := conservativeReceiver{current.call.From, receiver}
		for _, previous := range pass.receivers[key] {
			if !conservativeReceiverBefore(previous.call, current.call) {
				continue
			}
			if err := pass.addReceiverArguments(ctx, previous, current.call, result); err != nil {
				return err
			}
		}
	}
	return nil
}

// conservativeReceiverBefore excludes later calls and unrelated source files.
func conservativeReceiverBefore(previous, current *basetypes.Edge) bool {
	return previous.SourceFile == current.SourceFile && previous.Line > 0 && previous.SourceCol > 0 &&
		(previous.Line < current.Line || previous.Line == current.Line && previous.SourceCol < current.SourceCol)
}

// addReceiverArguments preserves both the possible mutation site and the observing result as opaque evidence.
func (pass *conservativeCalls) addReceiverArguments(ctx context.Context, previous conservativeInvocation, current, result *basetypes.Edge) error {
	for _, argument := range previous.arguments {
		if err := pass.add(ctx, current, argument.From, result); err != nil {
			return err
		}
		if err := externalflow.AddOpaqueDiagnostic(ctx, pass.graph, previous.call, result.To); err != nil {
			return err
		}
	}
	return nil
}
