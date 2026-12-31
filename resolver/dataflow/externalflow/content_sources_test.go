package externalflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestContentSourcesSelectsAllActualArguments(t *testing.T) {
	invocation := Invocation{Arguments: []*basetypes.Edge{
		{From: "format", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 1}},
		{From: "first-value", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 2}},
		{From: "second-value", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 3}},
		{From: "unknown-position", Kind: basetypes.EdgeArgOf},
	}}

	got := contentSources(invocation, basetypes.ContentPort{Kind: basetypes.ContentPortArgument, AllArguments: true})
	want := []string{"format", "first-value", "second-value"}
	if len(got) != len(want) {
		t.Fatalf("contentSources() = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("contentSources() = %v, want %v", got, want)
		}
	}
}

// TestReceiverContentAndOriginIdentity stay separate even when content contains multiple possible reads.
func TestReceiverContentAndOriginIdentity(t *testing.T) {
	port := basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}
	for _, test := range []struct {
		name             string
		objects, content []string
		known            bool
	}{
		{"one object with content", []string{"object"}, []string{"object", "read"}, true},
		{"ambiguous objects", []string{"left", "right"}, []string{"read"}, false},
		{"missing object", nil, []string{"read"}, false},
		{"empty content", []string{"object"}, []string{}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			invocation := Invocation{Call: &basetypes.Edge{Meta: map[string]any{
				basetypes.MetaCallReceiverValues:        test.objects,
				basetypes.MetaCallReceiverContentValues: test.content,
			}}}
			require.Equal(t, append([]string(nil), test.content...), contentSources(invocation, port))
			require.Equal(t, test.objects, identitySources(invocation, port))
			field := port
			field.Field = "body"
			require.Equal(t, test.objects, contentSources(invocation, field))
			pass := &materializer{}
			input, known, err := pass.actualOriginInput(t.Context(), invocation, basetypes.ContentOrigin{Port: port})
			require.NoError(t, err)
			require.Equal(t, test.known, known)
			if known {
				require.Equal(t, test.objects[0], input.object)
			}
		})
	}
}

// TestReceiverOriginContentBoundary keeps unresolved alias reads outside an origin-guarded content effect.
func TestReceiverOriginContentBoundary(t *testing.T) {
	call := &basetypes.Edge{
		To:       (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "string", TypeName: "ResponseBody", PkgName: "okhttp3", Language: basetypes.LanguageJava, IsResolved: true}).InitToNodeID(),
		ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0)), TargetModuleClass: basetypes.ModuleDependency,
		Meta: map[string]any{basetypes.MetaCallReceiverValues: []string{"body"}, basetypes.MetaCallReceiverContentValues: []string{"body", "opaque-read"}},
	}
	require.True(t, receiverOriginRequired(modelForInvocation(Invocation{Call: call})))
	require.Equal(t, []string{"body"}, contentSources(Invocation{Call: call}, basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}))
	require.False(t, receiverOriginRequired(nil))
	require.False(t, receiverOriginRequired(&basetypes.ContentModel{RequiredOrigins: []basetypes.ContentOrigin{{Port: basetypes.ContentPort{Kind: basetypes.ContentPortArgument, Position: 1}}}}))
	require.False(t, receiverOriginRequired(&basetypes.ContentModel{RequiredOrigins: []basetypes.ContentOrigin{{AnyOf: []basetypes.ContentOrigin{{Port: basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}}, {Port: basetypes.ContentPort{Kind: basetypes.ContentPortArgument, Position: 1}}}}}}))
}
