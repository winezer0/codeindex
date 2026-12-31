package externalflow

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestLiteralInputEvidence permits only explicit field-free constant arguments without value sources.
func TestLiteralInputEvidence(t *testing.T) {
	for _, sample := range []struct {
		name, kind, field string
		position          int
		literal           bool
		want              bool
	}{
		{"literal", basetypes.ContentPortArgument, "", 1, true, true},
		{"missing", basetypes.ContentPortArgument, "", 1, false, false},
		{"other position", basetypes.ContentPortArgument, "", 2, true, false},
		{"field", basetypes.ContentPortArgument, "Body", 1, true, false},
		{"receiver", basetypes.ContentPortReceiver, "", 0, true, false},
	} {
		t.Run(sample.name, func(t *testing.T) {
			meta := map[string]any{}
			if sample.literal {
				meta[basetypes.MetaCallLiteralArguments] = []string{"1"}
			}
			invocation := Invocation{Call: &basetypes.Edge{Meta: meta}}
			model := &basetypes.ContentModel{Effects: []basetypes.ContentEffect{{From: basetypes.ContentPort{Kind: sample.kind, Field: sample.field, Position: sample.position}}}}
			pass := materializer{}
			available, err := pass.modelInputsAvailable(t.Context(), invocation, model)
			require.NoError(t, err)
			require.Equal(t, sample.want, available)
		})
	}
}

// TestAllLiteralArgumentInputs distinguishes empty/default calls from missing or dynamic actual arguments.
func TestAllLiteralArgumentInputs(t *testing.T) {
	zero, one, two := basetypes.ExactArity(0), basetypes.ExactArity(1), basetypes.ExactArity(2)
	unknown := basetypes.ArityRange{Min: 0}
	for _, tc := range []struct {
		name     string
		count    *basetypes.ArityRange
		literals []string
		want     bool
	}{
		{"empty", &zero, nil, true}, {"all literal", &two, []string{"1", "2"}, true},
		{"missing literal", &two, []string{"1"}, false}, {"unknown value", &one, nil, false},
		{"unknown count", nil, nil, false}, {"expanded count", &unknown, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invocation := Invocation{Call: &basetypes.Edge{ArgCount: tc.count, Meta: map[string]any{basetypes.MetaCallLiteralArguments: tc.literals}}}
			model := &basetypes.ContentModel{Effects: []basetypes.ContentEffect{{From: basetypes.ContentPort{Kind: basetypes.ContentPortArgument, AllArguments: true}}}}
			pass := materializer{}
			available, err := pass.modelInputsAvailable(t.Context(), invocation, model)
			require.NoError(t, err)
			require.Equal(t, tc.want, available)
			require.False(t, literalContentInput(nil, model.Effects[0].From))
		})
	}
}

// TestFieldInputsRequireActualEvidence checks object, field, position, ownership and write barriers.
func TestFieldInputsRequireActualEvidence(t *testing.T) {
	for _, test := range []struct {
		name, object, field, owner, access string
		line                               int
		found                              bool
	}{
		{"actual read", "object", "Body", "owner", basetypes.ValueAccessRead, 2, true},
		{"other object", "other", "Body", "owner", basetypes.ValueAccessRead, 2, false},
		{"other field", "object", "Header", "owner", basetypes.ValueAccessRead, 2, false},
		{"other owner", "object", "Body", "other", basetypes.ValueAccessRead, 2, false},
		{"future", "object", "Body", "owner", basetypes.ValueAccessRead, 4, false},
		{"write only", "object", "Body", "owner", basetypes.ValueAccessWrite, 2, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := &basetypes.Node{ID: "read", Kind: basetypes.KindLocal, StartLine: test.line, StartCol: 1,
				Meta: map[string]any{basetypes.MetaMemoryLocation: test.object, basetypes.MetaFieldPath: test.field, basetypes.MetaCallerCallable: test.owner, basetypes.MetaValueAccess: test.access}}
			invocation := Invocation{Call: &basetypes.Edge{From: "owner", SourceFile: "f.go", Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaCallReceiverValues: []string{"object"}}}}
			pass := materializer{files: map[string][]*basetypes.Node{"f.go": {node}}, policy: Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }}}
			port := basetypes.ContentPort{Kind: basetypes.ContentPortReceiver, Field: "Body"}
			model := &basetypes.ContentModel{Effects: []basetypes.ContentEffect{{From: port, To: basetypes.ContentPort{Kind: basetypes.ContentPortReturn}}}}
			available, err := pass.modelInputsAvailable(t.Context(), invocation, model)
			require.NoError(t, err)
			require.Equal(t, test.found, available)
			if test.found {
				sources, err := pass.effectSources(t.Context(), invocation, port)
				require.NoError(t, err)
				require.Equal(t, []string{"read"}, sources)
				pass.files["f.go"] = append(pass.files["f.go"], &basetypes.Node{Kind: basetypes.KindLocal, StartLine: 2, StartCol: 2,
					Meta: map[string]any{basetypes.MetaMemoryLocation: "object", basetypes.MetaFieldPath: basetypes.ContentStorageField, basetypes.MetaCallerCallable: "owner", basetypes.MetaValueAccess: basetypes.ValueAccessWrite}})
				sources, err = pass.effectSources(t.Context(), invocation, port)
				require.NoError(t, err)
				require.Empty(t, sources, "a later opaque write must retain fallback")
			}
		})
	}
}

// TestDependencyContentIdentity prevents spelling and unrelated receiver types from becoming authority.
func TestDependencyContentIdentity(t *testing.T) {
	for _, test := range []struct {
		path, receiver, name string
		class                basetypes.ModuleClass
		arity                int
		modeled              bool
	}{
		{"github.com/go-resty/resty/v2", "Request", "Get", basetypes.ModuleDependency, 1, true},
		{"github.com/go-resty/resty/v2", "Response", "RawBody", basetypes.ModuleDependency, 0, true},
		{"github.com/go-resty/resty/v2", "Request", "Get", basetypes.ModuleLocalProject, 1, false},
		{"github.com/go-resty/resty/v2-extra", "Request", "Get", basetypes.ModuleDependency, 1, false},
		{"github.com/go-resty/resty/v3", "Request", "Get", basetypes.ModuleDependency, 1, false},
		{"github.com/go-resty/resty/v2", "Client", "Get", basetypes.ModuleDependency, 1, false},
		{"github.com/go-resty/resty/v2", "Request", "Get", basetypes.ModuleDependency, 2, false},
		{"github.com/go-resty/resty/v2", "Response", "Result", basetypes.ModuleDependency, 0, false},
	} {
		call := &basetypes.Edge{To: (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: test.name, TypeName: test.receiver, PkgName: test.path, Language: basetypes.LanguageGo, IsResolved: true}).InitToNodeID(), TargetModuleClass: test.class, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(test.arity))}
		require.Equal(t, test.modeled, modelForInvocation(Invocation{Call: call}) != nil, "%+v", test)
	}
}
