package dataflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/valueflow"
)

// TestFactoryReadReplay checks storage isolation, strong overwrite and caller budget failures.
func TestFactoryReadReplay(t *testing.T) {
	for _, name := range []string{"read", "overwrite", "other object", "budget", "policy error", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			location := valueflow.Location{ObjectID: "object", OwnerID: "caller", Key: valueflow.DecimalIndex("0")}
			write := &basetypes.Node{ID: "factory-write", Kind: basetypes.KindLocal, Name: factoryElementName, FilePath: "flow.kt", StartLine: 2, StartCol: 5,
				Meta: (basetypes.ValueBinding{ObjectID: location.ObjectID, OwnerID: location.OwnerID, Key: location.Key, Access: basetypes.ValueAccessWrite, Candidate: true}).Metadata()}
			read := graph_store.CloneNode(write)
			read.ID, read.Name, read.StartLine = "read", "$access_value", 4
			read.Meta[basetypes.MetaValueAccess] = basetypes.ValueAccessRead
			read.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionContainerProtocol
			writes := []*basetypes.Node{write}
			var limits LocationLimitResolver
			ctx := t.Context()
			wantSource := write.ID
			sentinel := errors.New("caller policy unavailable")
			switch name {
			case "overwrite", "budget":
				later := graph_store.CloneNode(write)
				later.ID, later.Name, later.StartLine = "later-write", "$access_value", 3
				later.Meta[basetypes.MetaValueProof] = basetypes.ValueProofVerified
				if name == "budget" {
					later.Meta[basetypes.MetaContainerKey] = valueflow.DecimalIndex("1").Identity()
				}
				writes = append(writes, later)
				wantSource = later.ID
				if name == "budget" {
					limits = func(string) (valueflow.Limits, error) {
						policy := valueflow.DefaultLimits()
						policy.MaxLocations = 1
						return policy, nil
					}
				}
			case "other object":
				read.Meta[basetypes.MetaMemoryLocation] = "other-object"
			case "policy error":
				limits = func(string) (valueflow.Limits, error) { return valueflow.Limits{}, sentinel }
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			err := materializeFactoryReads(ctx, graph, factoryReadContext{reads: map[string]*basetypes.Node{read.ID: read}, writes: map[string][]*basetypes.Node{"caller": writes}, limits: limits})
			switch name {
			case "budget":
				require.EqualError(t, err, basetypes.GapValueBindingBudget)
			case "policy error":
				require.ErrorIs(t, err, sentinel)
			case "cancelled":
				require.ErrorIs(t, err, context.Canceled)
			default:
				require.NoError(t, err)
				edges, err := graph_store.ReadInEdgesStrict(t.Context(), graph, read.ID)
				require.NoError(t, err)
				if name == "other object" {
					require.Empty(t, edges)
					return
				}
				require.Len(t, edges, 1)
				require.Equal(t, wantSource, edges[0].From)
				require.Equal(t, basetypes.ValueAssumptionContainerProtocol, edges[0].Meta[basetypes.MetaValueAssumption])
			}
		})
	}
}

// TestContainerFactoryBindings exercises exact identity, admission, cancellation and caller policy failures.
func TestContainerFactoryBindings(t *testing.T) {
	for _, name := range []string{"admitted", "budget", "policy error", "invalid policy", "cancelled", "unowned", "wrong call", "source function"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			callee := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "arrayOf", PkgName: "kotlin", Language: basetypes.LanguageKotlin, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true}).InitToNodeID()
			meta := map[string]any{basetypes.MetaCallerCallable: "caller", basetypes.MetaCallSiteID: "call", basetypes.MetaOccurrenceID: "occurrence"}
			result := &basetypes.Edge{From: callee, To: "target", Kind: basetypes.EdgeReturnsTo, SourceFile: "flow.kt", Line: 2, SourceCol: 5, Meta: meta}
			reference := &basetypes.Node{ID: "reference", Kind: basetypes.KindLocal, FilePath: "flow.kt", StartLine: 2, StartCol: 5,
				Meta: map[string]any{basetypes.MetaMemoryLocation: "object", basetypes.MetaCallerCallable: "caller", basetypes.MetaValueAccess: basetypes.ValueAccessBind, basetypes.MetaValueBindingTarget: "target"}}
			arguments := []*basetypes.Edge{{From: "input", To: callee, Kind: basetypes.EdgeArgOf, SourceFile: "flow.kt", Line: 2, SourceCol: 5,
				Meta: map[string]any{basetypes.MetaCallerCallable: "caller", basetypes.MetaCallSiteID: "call", basetypes.MetaOccurrenceID: "occurrence", basetypes.MetaArgIndex: 1}}}
			ctx := t.Context()
			var limits LocationLimitResolver
			sentinel := errors.New("policy unavailable")
			switch name {
			case "budget":
				other := graph_store.CloneEdge(arguments[0])
				other.Meta[basetypes.MetaArgIndex] = 2
				arguments = append(arguments, other)
				limits = func(string) (valueflow.Limits, error) {
					policy := valueflow.DefaultLimits()
					policy.MaxLocations = 1
					return policy, nil
				}
			case "policy error":
				limits = func(string) (valueflow.Limits, error) { return valueflow.Limits{}, sentinel }
			case "invalid policy":
				limits = func(string) (valueflow.Limits, error) { return valueflow.Limits{}, nil }
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "unowned":
				delete(reference.Meta, basetypes.MetaValueBindingTarget)
			case "wrong call":
				arguments[0].SourceCol = 8
			case "source function":
				result.From = "source-function"
			}
			require.NoError(t, graph.AddNodeContext(t.Context(), reference))
			err := materializeContainerFactories(ctx, graph, []*basetypes.Edge{result}, arguments, limits, nil)
			switch name {
			case "budget":
				require.EqualError(t, err, basetypes.GapValueBindingBudget)
			case "policy error":
				require.ErrorIs(t, err, sentinel)
			case "invalid policy":
				require.Error(t, err)
			case "cancelled":
				require.ErrorIs(t, err, context.Canceled)
			default:
				require.NoError(t, err)
				edges, err := graph_store.ReadOutEdgesStrict(t.Context(), graph, "input")
				require.NoError(t, err)
				if name == "admitted" {
					require.Len(t, edges, 1)
					require.True(t, basetypes.IsCandidateValueEdge(edges[0]))
				} else {
					require.Empty(t, edges)
				}
			}
		})
	}
}
