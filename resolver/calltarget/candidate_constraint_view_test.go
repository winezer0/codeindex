package calltarget

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type failingConstraintReader struct {
	graph_store.ContextQueryReader
	stage        string
	failure      error
	caller, root *basetypes.Node
}

// GetNodeContext injects errors at caller and parent lookup without replacing the constraint decision.
func (reader failingConstraintReader) GetNodeContext(_ context.Context, id string) (*basetypes.Node, error) {
	if reader.stage == "caller" || reader.stage == "parent" && id != reader.caller.ID {
		return nil, reader.failure
	}
	return reader.caller, nil
}

// FindNodesByNamesContext exposes a concrete receiver or an explicit backend failure.
func (reader failingConstraintReader) FindNodesByNamesContext(_ context.Context, _ []string) (map[string][]*basetypes.Node, error) {
	if reader.stage == "name" {
		return nil, reader.failure
	}
	return map[string][]*basetypes.Node{"Root": {reader.root}}, nil
}

// GetOutEdgesContext exposes a type-parent read or an explicit backend failure.
func (reader failingConstraintReader) GetOutEdgesContext(_ context.Context, _ string) ([]*basetypes.Edge, error) {
	if reader.stage == "adjacency" {
		return nil, reader.failure
	}
	return []*basetypes.Edge{{From: reader.root.ID, To: "parent", Kind: basetypes.EdgeExtends, Origin: basetypes.OriginASTInferred}}, nil
}

// TestCandidateConstraintViewReadFailures prevents unavailable facts from turning into a negative call decision.
func TestCandidateConstraintViewReadFailures(t *testing.T) {
	for _, stage := range []string{"caller", "name", "adjacency", "parent"} {
		t.Run(stage, func(t *testing.T) {
			caller := &basetypes.Node{Name: "caller", Kind: basetypes.KindFunction, PkgName: "sample", Language: basetypes.LanguageGo}
			caller.InitNodeID()
			root := &basetypes.Node{Name: "Root", Kind: basetypes.KindType, PkgName: "sample", Language: basetypes.LanguageGo, FilePath: "calls.go"}
			root.InitNodeID()
			edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaReceiverType: "Root", basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceTyped}}
			candidate := &basetypes.Node{Name: "Run", Kind: basetypes.KindMethod, TypeName: "Other", Language: basetypes.LanguageGo}
			failure := errors.New("backend read failed")
			view := NewCandidateConstraintView(failingConstraintReader{stage: stage, failure: failure, caller: caller, root: root})
			conflict, err := view.Conflict(t.Context(), edge, candidate)
			require.ErrorIs(t, err, failure)
			require.False(t, conflict)
		})
	}
	view := NewCandidateConstraintView(nil)
	_, err := view.Conflict(nil, nil, nil)
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = view.Conflict(ctx, nil, nil)
	require.ErrorIs(t, err, context.Canceled)
}
