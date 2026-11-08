package externalflow

import (
	"testing"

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
