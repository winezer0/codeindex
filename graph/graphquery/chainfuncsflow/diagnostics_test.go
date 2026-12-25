package chainfuncsflow

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestProjectionFailureMatchesDecision checks diagnostics and selection share one contract.
func TestProjectionFailureMatchesDecision(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Chain)
		want   ProjectionFailure
	}{
		{"success", func(*Chain) {}, ""},
		{"empty", func(c *Chain) { *c = Chain{} }, FailureChainInvalid},
		{"alignment", func(c *Chain) { c.Edges = nil }, FailureChainInvalid},
		{"node", func(c *Chain) { c.Nodes[0].ID = "" }, FailureNodeIdentity},
		{"edge", func(c *Chain) { c.Edges[0].Identity = "" }, FailureEdgeEvidence},
		{"owner", func(c *Chain) { c.Nodes[0].Owner.ID = "" }, FailureOwnerMissing},
		{"position", func(c *Chain) { c.Nodes[0].Owner.Position.Column = 0 }, FailurePositionMissing},
		{"transition", func(c *Chain) { c.Edges[0].Transition = "" }, FailureTransitionUnknown},
		{"local-conflict", func(c *Chain) { c.Nodes[1].Owner = testFunction("other") }, FailureTransitionUnknown},
		{"synthetic-evidence", func(c *Chain) { c.Edges[0].Identity = ""; c.Edges[0].ProjectionIdentity = "proven" }, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chain := testChain()
			test.change(&chain)
			require.Equal(t, test.want, chain.ProjectionFailure())
			_, valid := Project(chain)
			require.Equal(t, test.want == "", valid)
		})
	}
}
