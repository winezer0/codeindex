package externalflow

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestSystemStringModelsPropagateContent verifies actual input-to-result effects without sanitizer claims.
func TestSystemStringModelsPropagateContent(t *testing.T) {
	for _, tc := range []struct {
		language, pkg, receiver, name, id string
		layer                             basetypes.SystemLayer
		argc                              int
	}{
		{"go", "strings", "", "TrimSpace", "go.strings.trimspace", basetypes.SystemLayerStdlib, 1},
		{"java", "java.lang", "String", "trim", "java.string.trim", basetypes.SystemLayerStdlib, 0},
		{"java", "java.lang", "String", "strip", "java.string.strip", basetypes.SystemLayerStdlib, 0},
		{"java", "java.lang", "String", "substring", "java.string.substring", basetypes.SystemLayerStdlib, 1},
		{"java", "java.lang", "String", "substring", "java.string.substring", basetypes.SystemLayerStdlib, 2},
		{"java", "java.lang", "Character", "toChars", "java.character.tochars", basetypes.SystemLayerStdlib, 1},
		{"python", "", "str", "strip", "python.str.strip", basetypes.SystemLayerBuiltin, 0},
		{"python", "", "str", "removeprefix", "python.str.removeprefix", basetypes.SystemLayerBuiltin, 1},
		{"python", "", "str", "removesuffix", "python.str.removesuffix", basetypes.SystemLayerBuiltin, 1},
	} {
		t.Run(tc.id, func(t *testing.T) {
			graph := graph_memory.New()
			arity := basetypes.ExactArity(tc.argc)
			kind := basetypes.KindFunction
			if tc.receiver != "" {
				kind = basetypes.KindMethod
			}
			target := (basetypes.ToNode{NodeKind: kind, Name: tc.name, TypeName: tc.receiver, PkgName: tc.pkg, Language: tc.language, SystemLayer: tc.layer, IsResolved: true}).InitToNodeID()
			call := &basetypes.Edge{From: "owner", To: target, Kind: basetypes.EdgeCalls, ArgCount: &arity, SourceFile: "service", Line: 1, SourceCol: 1,
				Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence", basetypes.MetaCallerCallable: "owner"}}
			invocation := Invocation{Call: call}
			// Missing runtime and a different host platform must not suppress content evidence.
			call.Meta[basetypes.MetaSystemPlatform] = "linux"
			if tc.receiver == "" || tc.receiver == "Character" {
				arg := graph_store.CloneEdge(call)
				arg.From, arg.Kind = "input", basetypes.EdgeArgOf
				arg.Meta[basetypes.MetaArgIndex] = 1
				invocation.Arguments = []*basetypes.Edge{arg}
			} else {
				call.Meta[basetypes.MetaCallReceiverValues] = []string{"input"}
				for position := 1; position <= tc.argc; position++ {
					arg := graph_store.CloneEdge(call)
					arg.From, arg.Kind = "selector", basetypes.EdgeArgOf
					arg.Meta[basetypes.MetaArgIndex] = position
					invocation.Arguments = append(invocation.Arguments, arg)
				}
			}
			result := graph_store.CloneEdge(call)
			result.From, result.To, result.Kind = target, "output", basetypes.EdgeReturnsTo
			result.Meta[basetypes.MetaReturnPosition] = 0
			invocation.Results = []*basetypes.Edge{result}
			model := modelForInvocation(Invocation{Call: call})
			require.NotNil(t, model)
			require.Equal(t, tc.id, model.ID)
			covered, err := Materialize(t.Context(), graph, []Invocation{invocation}, Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }})
			require.NoError(t, err)
			require.True(t, covered[basetypes.StableEdgeSignature(result)])
			sequence, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeValueFlow)
			require.NoError(t, err)
			matched := false
			for edge := range sequence {
				require.NotEqual(t, "selector", edge.From, "selector arguments are not returned content")
				if edge.From == "input" && edge.To == "output" {
					require.Equal(t, tc.id, edge.Meta[basetypes.MetaContentModel])
					matched = true
				}
			}
			require.True(t, matched)
			wrong := basetypes.ExactArity(10)
			call.ArgCount = &wrong
			require.Nil(t, modelForInvocation(Invocation{Call: call}))
			call.ArgCount = &arity
			if tc.language == basetypes.LanguageJava {
				call.To = (basetypes.ToNode{NodeKind: kind, Name: tc.name, TypeName: tc.receiver, PkgName: "vendor", Language: tc.language, SystemLayer: tc.layer, IsResolved: true}).InitToNodeID()
				require.Nil(t, modelForInvocation(Invocation{Call: call}), "vendor homonyms cannot acquire a standard-library model")
			}
			call.To = (basetypes.ToNode{NodeKind: kind, Name: tc.name, TypeName: tc.receiver, PkgName: tc.pkg, Language: tc.language, SystemLayer: tc.layer}).InitToNodeID()
			require.Nil(t, modelForInvocation(Invocation{Call: call}))
		})
	}
}

// TestSystemVersionDoesNotSuppressBehavior preserves content across deployment assumptions.
func TestSystemVersionDoesNotSuppressBehavior(t *testing.T) {
	arity := basetypes.ExactArity(1)
	target := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "removeprefix", TypeName: "str", Language: basetypes.LanguagePython, SystemLayer: basetypes.SystemLayerBuiltin, IsResolved: true}).InitToNodeID()
	for _, tc := range []struct {
		version string
		modeled bool
	}{{"3.9", true}, {"3.10", true}, {"3.8", true}, {"", true}} {
		t.Run(tc.version, func(t *testing.T) {
			call := &basetypes.Edge{To: target, ArgCount: &arity, Meta: map[string]any{basetypes.MetaSystemVersion: tc.version}}
			model := modelForInvocation(Invocation{Call: call})
			require.Equal(t, tc.modeled, model != nil)
			if tc.modeled {
				require.Equal(t, "python.str.removeprefix", model.ID)
			}
		})
	}
}
