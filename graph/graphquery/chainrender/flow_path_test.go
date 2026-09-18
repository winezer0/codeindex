package chainrender

import (
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestRenderGraphPathKeepsRelationKinds(t *testing.T) {
	path := toolscontract.GraphPath{
		NodeIDs: []string{"source", "host", "sink"},
		Edges: []toolscontract.EdgeInfo{
			{From: "source", To: "host", Kind: basetypes.EdgeValueFlow},
			{From: "host", To: "sink", Kind: basetypes.EdgeArgOf},
		},
	}
	nodes := map[string]toolscontract.NodeInfo{
		"source": {ID: "source", QualName: "request.Query"},
		"host":   {ID: "host", Name: "safe.host"},
		"sink":   {ID: "sink", QualName: "os/exec.Command"},
	}
	if got, want := RenderGraphPath(path, nodes), "request.Query → value_flow → safe.host → arg_of → os/exec.Command"; got != want {
		t.Fatalf("RenderGraphPath() = %q, want %q", got, want)
	}
}
