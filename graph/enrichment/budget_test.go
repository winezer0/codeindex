package enrichment

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graphquery"
)

// TestNativeEnhancementBudgetDefaults preserves all production extraction and discovery bounds.
func TestNativeEnhancementBudgetDefaults(t *testing.T) {
	want := FullValueFlowBudget{MaxCandidates: 64, MaxTraversalDepth: 3, MaxTraversalNodes: 256, MaxTraversalEdges: 512, MaxFunctionFanout: 32, MaxValueFlowEdges: 5000, MaxFunctionComplexity: 50, MaxLoopDepth: 8}
	if got := DefaultFullValueFlowBudget(); got != want {
		t.Fatalf("defaults=%+v want=%+v", got, want)
	}
	if got := NormalizeFullValueFlowBudget(FullValueFlowBudget{}); got != want {
		t.Fatalf("normalized=%+v want=%+v", got, want)
	}
	bounded := FullValueFlowBudget{MaxCandidates: 1, MaxTraversalDepth: 2, MaxTraversalNodes: 3, MaxTraversalEdges: 4, MaxFunctionFanout: 5, MaxValueFlowEdges: 6, MaxFunctionComplexity: 7, MaxLoopDepth: 8}
	if got := NormalizeFullValueFlowBudget(bounded); got != bounded {
		t.Fatalf("caller limits changed: %+v", got)
	}
}

// TestNativeEnhancementCandidatesPreserveIndependentCapabilities detaches evidence and sorts identities.
func TestNativeEnhancementCandidatesPreserveIndependentCapabilities(t *testing.T) {
	input := []FullValueFlowCandidate{
		{FilePath: " b.go ", FunctionID: " owner ", Language: " go ", GapCodes: []string{graphquery.GapMemoryBindingMissing}, Evidence: []string{"original"}},
		{FilePath: "b.go", FunctionID: "owner", Capability: CapabilityMemoryBinding},
		{FilePath: "b.go", FunctionID: "owner", Capability: CapabilityReturnBinding},
		{FilePath: "a.go", FunctionID: "first", Capability: CapabilityValueFlow},
		{FilePath: "", FunctionID: "invalid"},
	}
	got := NormalizeFullValueFlowCandidates(input)
	if len(got) != 3 || got[0].FunctionID != "first" || got[1].Capability != CapabilityMemoryBinding || got[2].Capability != CapabilityReturnBinding {
		t.Fatalf("candidates=%+v", got)
	}
	got[1].Evidence[0], got[1].GapCodes[0] = "changed", "changed"
	if input[0].Evidence[0] != "original" || input[0].GapCodes[0] != graphquery.GapMemoryBindingMissing {
		t.Fatal("normalized candidates share mutable evidence")
	}
	if got := NormalizeGapCodes([]string{" future-gap ", "", "a", "future-gap"}); !reflect.DeepEqual(got, []string{"a", "future-gap"}) {
		t.Fatalf("normalized gaps=%v", got)
	}
}

// TestNativeEnhancementIdentitySeparatesRevisionCapabilityAndEveryBudget prevents cross-attempt reuse.
func TestNativeEnhancementIdentitySeparatesRevisionCapabilityAndEveryBudget(t *testing.T) {
	candidate := FullValueFlowCandidate{FilePath: "a.go", FunctionID: "owner", Capability: CapabilityValueFlow}
	budget := DefaultFullValueFlowBudget()
	key := UpgradeIdentity(candidate, "revision-one", budget)
	if CandidateIdentity(candidate) != "a.go\x00owner\x00value_flow" || key == UpgradeIdentity(candidate, "revision-two", budget) {
		t.Fatal("candidate or revision identity changed")
	}
	for index := range reflect.TypeOf(budget).NumField() {
		changed := budget
		field := reflect.ValueOf(&changed).Elem().Field(index)
		if field.Kind() == reflect.Bool {
			field.SetBool(!field.Bool())
		} else {
			field.SetInt(field.Int() + 1)
		}
		if key == UpgradeIdentity(candidate, "revision-one", changed) {
			t.Fatalf("budget field %s was ignored", reflect.TypeOf(budget).Field(index).Name)
		}
	}
	other := candidate
	other.Capability = CapabilityMemoryBinding
	if key == UpgradeIdentity(other, "revision-one", budget) {
		t.Fatal("independent capabilities share an attempt")
	}
	left := []FullValueFlowCandidate{candidate, {FilePath: "b.go", FunctionID: "another"}}
	right := []FullValueFlowCandidate{left[1], left[0]}
	if CandidateSetIdentity(left) != CandidateSetIdentity(right) {
		t.Fatal("candidate set identity depends on discovery order")
	}
}

// TestNativeEnhancementCapabilities preserves the existing gap-to-extraction contract.
func TestNativeEnhancementCapabilities(t *testing.T) {
	for _, test := range []struct{ gap, capability string }{
		{graphquery.GapMissingValueFlow, CapabilityValueFlow},
		{graphquery.GapSourceBindingMissing, CapabilityValueFlow},
		{graphquery.GapAccessValueFlowUnproven, CapabilityValueFlow},
		{graphquery.GapMissingReturnBinding, CapabilityReturnBinding},
		{graphquery.GapSlotConflict, CapabilityReturnBinding},
		{graphquery.GapMemoryBindingMissing, CapabilityMemoryBinding},
		{graphquery.GapFieldBindingMissing, CapabilityFieldBinding},
		{graphquery.GapContainerBindingMissing, CapabilityContainerBinding},
		{graphquery.GapCandidateScopeUnresolved, CapabilityCandidateScope},
		{graphquery.GapCallbackContextUnsupported, CapabilityCallbackDispatch},
		{graphquery.GapAsyncContextUnsupported, CapabilityAsyncDispatch},
		{"unknown-producer-gap", ""},
	} {
		t.Run(test.gap, func(t *testing.T) {
			if got := CapabilityForGap(test.gap); got != test.capability {
				t.Fatalf("capability=%q want=%q", got, test.capability)
			}
		})
	}
}
