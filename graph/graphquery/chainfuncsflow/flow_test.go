package chainfuncsflow

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// testFunction supplies a concrete scoped definition without external fixtures.
func testFunction(id string) Function {
	return Function{ID: id, Name: id, Position: Position{File: id + ".go", Line: 1, Column: 1}}
}

// testChain supplies local data movement followed by a concrete function call.
func testChain() Chain {
	a, b := testFunction("A"), testFunction("B")
	return Chain{
		Nodes: []Node{
			{ID: "input", Name: "input", Position: Position{File: "a.go", Line: 12, Column: 1}, Owner: a},
			{ID: "field", Name: "field", Position: Position{File: "a.go", Line: 13, Column: 2}, Owner: a},
			{ID: "sink", Name: "Run", Position: Position{File: "b.go", Line: 9, Column: 3}, Owner: b},
		},
		Edges:       []Edge{{Identity: "value@12:1", Transition: TransitionLocal}, {Identity: "call@13:2", Transition: TransitionCall}},
		EndpointAPI: "exec.Run",
	}
}

// TestProjectionPreservesFunctionOccurrences checks local collapse and real call/return structure.
func TestProjectionPreservesFunctionOccurrences(t *testing.T) {
	tests := []struct {
		name        string
		change      func(*Chain)
		functions   []Function
		transitions []Transition
	}{
		{"local-data", func(*Chain) {}, []Function{testFunction("A"), testFunction("B")}, []Transition{TransitionCall}},
		{"self-recursion", func(c *Chain) { c.Edges[0].Transition = TransitionCall }, []Function{testFunction("A"), testFunction("A"), testFunction("B")}, []Transition{TransitionCall, TransitionCall}},
		{"return-reentry", func(c *Chain) {
			c.Nodes[1].Owner = testFunction("B")
			c.Nodes[2].Owner = testFunction("A")
			c.Edges[0].Transition = TransitionCall
			c.Edges[1].Transition = TransitionReturn
		}, []Function{testFunction("A"), testFunction("B"), testFunction("A")}, []Transition{TransitionCall, TransitionReturn}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chain := testChain()
			test.change(&chain)
			before := testChain()
			test.change(&before)
			flow, valid := Project(chain)
			require.True(t, valid)
			require.Equal(t, test.functions, flow.Functions)
			require.Equal(t, test.transitions, flow.Transitions)
			require.Equal(t, before, chain)
			require.NotEmpty(t, flow.Key(true))
		})
	}
}

// TestIncompleteFactsRemainIndependent checks unknown ownership, endpoints and edge alignment.
func TestIncompleteFactsRemainIndependent(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Chain)
	}{
		{"empty", func(c *Chain) { *c = Chain{} }},
		{"missing-node-id", func(c *Chain) { c.Nodes[1].ID = "" }},
		{"missing-edge-id", func(c *Chain) { c.Edges[0].Identity = "" }},
		{"misaligned", func(c *Chain) { c.Edges = c.Edges[:1] }},
		{"missing-owner", func(c *Chain) { c.Nodes[1].Owner.ID = "" }},
		{"unknown-definition", func(c *Chain) { c.Nodes[1].Owner.Position.Column = 0 }},
		{"unknown-transition", func(c *Chain) { c.Edges[0].Transition = "" }},
		{"unproven-local", func(c *Chain) { c.Nodes[1].Owner = testFunction("other") }},
	} {
		t.Run(test.name, func(t *testing.T) {
			chain := testChain()
			test.change(&chain)
			flow, valid := Project(chain)
			require.False(t, valid)
			require.Equal(t, Flow{}, flow)
		})
	}
}

// TestFlowIdentitySeparatesBodiesAndEndpoints checks concrete identity instead of names or text.
func TestFlowIdentitySeparatesBodiesAndEndpoints(t *testing.T) {
	flow, valid := Project(testChain())
	require.True(t, valid)
	withAPI, withoutAPI := flow.Key(true), flow.Key(false)
	flow.EndpointAPI = "exec.Output"
	require.NotEqual(t, withAPI, flow.Key(true))
	require.Equal(t, withoutAPI, flow.Key(false))
	flow.Functions[1].ID = "B.closure"
	require.NotEqual(t, withoutAPI, flow.Key(false))
	flow.Functions[1].ID = "B"
	flow.Functions[1].Position.File = "other/B.go"
	require.NotEqual(t, withoutAPI, flow.Key(false))
	flow.Functions[1].Position.File = "B.go"
	flow.Transitions[0] = TransitionReturn
	require.NotEqual(t, withoutAPI, flow.Key(false))
}

// TestMalformedFlowCannotProduceIdentity checks public Flow values independently of Project.
func TestMalformedFlowCannotProduceIdentity(t *testing.T) {
	for _, flow := range []Flow{
		{}, {Functions: []Function{{}}},
		{Functions: []Function{testFunction("A"), testFunction("B")}},
		{Functions: []Function{testFunction("A"), testFunction("B")}, Transitions: []Transition{TransitionLocal}},
		{Functions: []Function{testFunction("A")}},
	} {
		require.Empty(t, flow.Key(true))
	}
}

// TestProjectionWithoutEndpointKeepsExplicitGranularity requires an API only for API-aware keys.
func TestProjectionWithoutEndpointKeepsExplicitGranularity(t *testing.T) {
	chain := testChain()
	chain.EndpointAPI = ""
	flow, valid := Project(chain)
	require.True(t, valid)
	require.NotEmpty(t, flow.Key(false))
	require.Empty(t, flow.Key(true))
	require.Empty(t, ExactKey(chain))
}

// TestExactIdentityPreservesOccurrences checks source coordinates and full call identities.
func TestExactIdentityPreservesOccurrences(t *testing.T) {
	base := ExactKey(testChain())
	require.NotEmpty(t, base)
	for _, test := range []struct {
		name    string
		change  func(*Chain)
		invalid bool
	}{
		{"source-column", func(c *Chain) { c.Nodes[0].Position.Column++ }, false},
		{"sink-column", func(c *Chain) { c.Nodes[2].Position.Column++ }, false},
		{"call-occurrence", func(c *Chain) { c.Edges[1].Identity = "call@14:2" }, false},
		{"endpoint", func(c *Chain) { c.EndpointAPI = "exec.Output" }, false},
		{"repeated-node", func(c *Chain) { c.Nodes[1].ID = c.Nodes[0].ID }, false},
		{"missing-source", func(c *Chain) { c.Nodes[0].Position.Column = 0 }, true},
		{"missing-edge", func(c *Chain) { c.Edges[0].Identity = "" }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			chain := testChain()
			test.change(&chain)
			key := ExactKey(chain)
			require.NotEqual(t, base, key)
			if test.invalid {
				require.Empty(t, key)
			} else {
				require.NotEmpty(t, key)
			}
		})
	}
}

// TestDescriptionsAreDisplayOnly checks exact rendering and unknown-coordinate handling.
func TestDescriptionsAreDisplayOnly(t *testing.T) {
	chain := testChain()
	require.Equal(t, "a.go:12:input → a.go:13:field → b.go:9:Run", Description(chain))
	chain.Nodes[1] = chain.Nodes[0]
	require.Equal(t, "a.go:12:input → b.go:9:Run", Description(chain))
	chain.Nodes[0].Position.Line = 0
	require.Empty(t, Description(chain))
	require.Empty(t, Description(Chain{}))
}

// TestProjectionIdentityNeverWeakensExact separates proven synthetic hops from occurrence evidence.
func TestProjectionIdentityNeverWeakensExact(t *testing.T) {
	chain := testChain()
	chain.Edges[0].Identity = ""
	chain.Edges[0].ProjectionIdentity = "proven-dispatch-at-caller"
	flow, valid := Project(chain)
	require.True(t, valid)
	require.Equal(t, []Function{testFunction("A"), testFunction("B")}, flow.Functions)
	require.Empty(t, ExactKey(chain))
	chain.Edges[0].Transition = ""
	_, valid = Project(chain)
	require.False(t, valid)
}
