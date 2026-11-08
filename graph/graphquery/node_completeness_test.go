package graphquery

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestMergeNodeCompleteness keeps both old and new located gaps without sharing metadata.
func TestMergeNodeCompleteness(t *testing.T) {
	first := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, FilePath: "main.c", Line: 3, Column: 4}
	second := basetypes.StageDiagnostic{Code: GapSourceBindingMissing, FilePath: "main.c", Line: 5, Column: 6}
	preferred := &basetypes.Node{ID: "node", Name: "preferred", Meta: map[string]any{"nested": map[string]any{"value": "unchanged"}}}
	additional := &basetypes.Node{ID: "node", Name: "older"}
	if err := basetypes.AddValueFlowDiagnostic(preferred, first); err != nil {
		t.Fatal(err)
	}
	if err := basetypes.AddValueFlowDiagnostic(additional, second); err != nil {
		t.Fatal(err)
	}
	merged, err := MergeNodeCompleteness(preferred, additional)
	if err != nil {
		t.Fatal(err)
	}
	got, err := basetypes.ValueFlowDiagnostics(merged)
	if err != nil || !reflect.DeepEqual(got, []basetypes.StageDiagnostic{first, second}) || merged.Name != "preferred" {
		t.Fatalf("merged=%+v diagnostics=%+v err=%v", merged, got, err)
	}
	merged.Meta["nested"].(map[string]any)["value"] = "changed"
	if preferred.Meta["nested"].(map[string]any)["value"] != "unchanged" {
		t.Fatal("merged metadata aliases preferred node")
	}
	original, err := basetypes.ValueFlowDiagnostics(additional)
	if err != nil || !reflect.DeepEqual(original, []basetypes.StageDiagnostic{second}) {
		t.Fatal("additional diagnostics changed")
	}
}

// TestMergeNodeCompletenessBoundaries preserves nil inputs and rejects malformed evidence on either side.
func TestMergeNodeCompletenessBoundaries(t *testing.T) {
	for _, name := range []string{"nil", "preferred", "additional", "invalid preferred", "invalid additional"} {
		t.Run(name, func(t *testing.T) {
			var preferred, additional *basetypes.Node
			switch name {
			case "preferred":
				preferred = &basetypes.Node{ID: "node"}
			case "additional":
				additional = &basetypes.Node{ID: "node"}
			case "invalid preferred":
				preferred = &basetypes.Node{Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: "invalid"}}
			case "invalid additional":
				preferred, additional = &basetypes.Node{}, &basetypes.Node{Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: "invalid"}}
			}
			got, err := MergeNodeCompleteness(preferred, additional)
			if name == "invalid preferred" || name == "invalid additional" {
				if err == nil || got != nil {
					t.Fatalf("invalid evidence accepted: %+v %v", got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if name == "nil" && got != nil || name != "nil" && (got == nil || got.ID != "node" || got == preferred || got == additional) {
				t.Fatalf("boundary=%+v", got)
			}
		})
	}
}
