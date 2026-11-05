package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/valueflow"
)

// TestModelSelectionRequiresExactSignature rejects unresolved identities and wrong invocation arities.
func TestModelSelectionRequiresExactSignature(t *testing.T) {
	t.Run("classified standard interface", func(t *testing.T) {
		arity := basetypes.ExactArity(1)
		call := &basetypes.Edge{To: (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Read", TypeName: "Reader", PkgName: "io", Language: basetypes.LanguageGo, IsResolved: true}).ToNodeID(), ArgCount: &arity, TargetModuleClass: basetypes.ModuleStandardLibrary}
		if modelForCall(call) == nil {
			t.Fatal("authoritatively classified standard interface was ignored")
		}
		call.TargetModuleClass = basetypes.ModuleLocalProject
		if modelForCall(call) != nil {
			t.Fatal("package spelling replaced standard-library identity")
		}
	})
	for _, test := range []struct {
		name     string
		resolved bool
		arity    int
		modeled  bool
	}{
		{"Get", true, 1, true}, {"Get", false, 1, false}, {"Get", true, 2, false}, {"missing", true, 1, false},
	} {
		arity := basetypes.ExactArity(test.arity)
		call := &basetypes.Edge{To: (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: test.name, PkgName: "net/http", Language: basetypes.LanguageGo, IsResolved: test.resolved, SystemLayer: basetypes.SystemLayerStdlib}).ToNodeID(), ArgCount: &arity}
		if got := modelForCall(call); (got != nil) != test.modeled {
			t.Fatalf("%+v model=%v", test, got)
		}
	}
	if modelForCall(nil) != nil {
		t.Fatal("nil invocation admitted")
	}
}

// TestModelLimitsFailClosed checks shared admission, normalized local limits and cancellation.
func TestModelLimitsFailClosed(t *testing.T) {
	sentinel := errors.New("limit lookup")
	pass := materializer{used: map[string]int{}, policy: Policy{Limits: func(string) (valueflow.Limits, error) { return valueflow.Limits{MaxStates: 1}, nil }}}
	if err := pass.admit("owner"); err != nil {
		t.Fatal(err)
	}
	if err := pass.admit("owner"); err == nil {
		t.Fatal("budget overflow admitted")
	}
	pass.policy.Limits = func(string) (valueflow.Limits, error) { return valueflow.Limits{}, sentinel }
	if !errors.Is(pass.admit("owner"), sentinel) {
		t.Fatal("lookup failure lost")
	}
	pass.policy.Admit = func(string) error { return sentinel }
	if !errors.Is(pass.admit("owner"), sentinel) {
		t.Fatal("shared authority bypassed")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Materialize(ctx, graph_memory.New(), []Invocation{{Call: &basetypes.Edge{}}}, Policy{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
}

// TestModelScopeCannotCloseFallback checks authoritative scope errors and unsupported operation kinds.
func TestModelScopeCannotCloseFallback(t *testing.T) {
	pass := materializer{}
	if valid, err := pass.invocationValuesValid(t.Context(), Invocation{}); valid || err != nil {
		t.Fatal("missing policy admitted")
	}
	sentinel := errors.New("scope lookup")
	pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
	if valid, err := pass.invocationValuesValid(t.Context(), Invocation{Call: &basetypes.Edge{From: "owner"}, Arguments: []*basetypes.Edge{{From: "input"}}, Results: []*basetypes.Edge{{To: "result"}}}); valid || !errors.Is(err, sentinel) {
		t.Fatalf("valid=%v error=%v", valid, err)
	}
	if valid, err := pass.validValues(t.Context(), "owner", "", "result"); valid || err != nil {
		t.Fatal("empty value admitted")
	}
	model := &basetypes.ContentModel{Effects: []basetypes.ContentEffect{{From: basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}, To: basetypes.ContentPort{Kind: basetypes.ContentPortCallback}}}}
	if supportedModel(model) {
		t.Fatal("unsupported model discharged")
	}
	if containsSlot([]int{0}, 1) || !containsSlot([]int{0}, 0) {
		t.Fatal("return slots collapsed")
	}
}

// TestForeignValuesCannotProduceModelEffects keeps scope-rejected callback and output bindings out of the graph.
func TestForeignValuesCannotProduceModelEffects(t *testing.T) {
	pass := materializer{graph: graph_memory.New(), policy: Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return false, nil }}}
	invocation := Invocation{Call: &basetypes.Edge{From: "owner"}, Arguments: []*basetypes.Edge{{From: "foreign", Meta: map[string]any{basetypes.MetaArgIndex: 1}}}}
	model := &basetypes.ContentModel{ID: "scope.test", Version: 1}
	if err := pass.callbackInvocation(t.Context(), invocation, invocation.Arguments[0], "callback"); err != nil {
		t.Fatal(err)
	}
	if err := pass.transferResult(t.Context(), invocation, &basetypes.Edge{To: "output"}, 1, model); err != nil {
		t.Fatal(err)
	}
	if err := pass.refineOutput(t.Context(), invocation, &basetypes.Node{ID: "output"}, 1, model); err != nil {
		t.Fatal(err)
	}
	if err := pass.refineOutput(t.Context(), invocation, &basetypes.Node{ID: "output"}, 2, model); err != nil {
		t.Fatal(err)
	}
	metadata := modelMetadata(nil, model)
	if metadata[basetypes.MetaValueProof] != basetypes.ValueProofVerified {
		t.Fatal("new exact operation lost its proof")
	}
}
