package toolscontract

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestSourceOperationIdentity preserves every syntax identity across projection, cloning and JSON.
func TestSourceOperationIdentity(t *testing.T) {
	expression := basetypes.SyntaxFact{Type: "identifier", Text: "value", StartByte: 22, EndByte: 27, StartLine: 3, StartCol: 5, EndLine: 3, EndCol: 10}
	fact := basetypes.SourceOperationFact{SyntaxFact: expression, Owner: expression, BindingsAvailable: true, Expressions: []basetypes.SyntaxFact{expression}, Calls: []basetypes.SourceCallSyntaxFact{{Call: expression, Arguments: []basetypes.SourceArgumentSyntaxFact{{Expression: expression, Position: 2, Name: "named", Expanded: true}}}}, Results: []basetypes.SourceResultSyntaxFact{{Call: expression, Target: expression, ReturnPosition: 1, Ignored: true}}, Returns: []basetypes.SyntaxFact{expression}}
	operation := SourceOperationFromFact(fact)
	fact.NamedReturns = []basetypes.SourceNamedReturnSyntaxFact{{Declaration: expression, ReturnPosition: 1}}
	fact.ForwardedReturns = []basetypes.SourceForwardedReturnSyntaxFact{{Call: expression, ResultCount: 2}}
	fact.TransparentReturns = []basetypes.SourceReturnSyntaxFact{{Expression: expression, ReturnPosition: 1}}
	fact.ProjectedReturns = []basetypes.SourceProjectedReturnSyntaxFact{{Expression: expression, ValuePath: []int{1, 0}}}
	fact.Results[0].ValuePath = []int{1, 0}
	fact.Accesses = []basetypes.SourceAccessSyntaxFact{{Expression: expression, Base: expression, Kind: basetypes.SourceAccessMember, Written: true}}
	fact.ReceiverUses = []basetypes.SyntaxFact{expression}
	fact.BindingGaps = []string{basetypes.SourceGapComponentCalls}
	operation = SourceOperationFromFact(fact)
	data, err := json.Marshal(operation)
	if err != nil {
		t.Fatal(err)
	}
	var decoded SourceOperation
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(operation, decoded) {
		t.Fatal("JSON lost syntax identity")
	}
	clone := CloneSourceOperation(operation)
	clone.ReceiverUses[0].Text = "changed"
	clone.BindingGaps[0] = "changed"
	if operation.ReceiverUses[0].Text != "value" || operation.BindingGaps[0] != basetypes.SourceGapComponentCalls {
		t.Fatal("receiver uses or binding gaps escaped snapshot boundary")
	}
	clone.ProjectedReturns[0].ValuePath[0] = 9
	clone.Results[0].ValuePath[1] = 9
	clone.Accesses[0].Written = false
	fact.ProjectedReturns[0].ValuePath[1] = 9
	if operation.ProjectedReturns[0].ValuePath[0] != 1 || operation.ProjectedReturns[0].ValuePath[1] != 0 || operation.Results[0].ValuePath[1] != 0 || !operation.Accesses[0].Written {
		t.Fatal("projection paths or accesses escaped snapshot boundary")
	}
	clone.ForwardedReturns[0].Call.Text = "changed"
	fact.ForwardedReturns[0].ResultCount = 9
	if operation.ForwardedReturns[0].Call.Text != "value" || operation.ForwardedReturns[0].ResultCount != 2 {
		t.Fatal("forwarded result identity escaped snapshot boundary")
	}
	if !reflect.DeepEqual(operation.SourceFact(), decoded.SourceFact()) {
		t.Fatal("reverse projection lost forwarding identity")
	}
	clone.TransparentReturns[0].Expression.Text = "changed"
	fact.TransparentReturns[0].ReturnPosition = 9
	if operation.TransparentReturns[0].Expression.Text != "value" || operation.TransparentReturns[0].ReturnPosition != 1 {
		t.Fatal("transparent result identity escaped snapshot boundary")
	}
	clone.NamedReturns[0].Declaration.Text = "changed"
	fact.NamedReturns[0].ReturnPosition = 9
	if operation.NamedReturns[0].Declaration.Text != "value" || operation.NamedReturns[0].ReturnPosition != 1 {
		t.Fatal("named result identity escaped snapshot boundary")
	}
	clone.Expressions[0].Text, clone.Calls[0].Arguments[0].Name, clone.Results[0].ReturnPosition, clone.Returns[0].Text = "changed", "changed", 9, "changed"
	fact.Expressions[0].Text, fact.Calls[0].Arguments[0].Position = "changed", 9
	if operation.Expressions[0].Text != "value" || operation.Calls[0].Arguments[0].Name != "named" || operation.Calls[0].Arguments[0].Position != 2 || operation.Results[0].ReturnPosition != 1 || operation.Returns[0].Text != "value" {
		t.Fatal("mutable syntax slices escaped snapshot boundary")
	}
}
