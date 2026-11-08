package finding

import (
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

func TestSemanticPathIdentityIgnoresEdgeMetadata(t *testing.T) {
	source := &toolscontract.NodeInfo{FilePath: "./main.go", StartLine: 10, StartCol: 2, QualName: "main.source"}
	target := &toolscontract.NodeInfo{FilePath: "main.go", StartLine: 20, StartCol: 4, QualName: "main.sink"}
	first := []PathHop{{From: source, Edge: &toolscontract.EdgeInfo{Kind: "calls", Origin: "direct", Line: 11}, To: target}}
	second := []PathHop{{From: source, Edge: &toolscontract.EdgeInfo{Kind: "spawns", Origin: "inferred", Line: 99}, To: target}}

	if got, want := SemanticPathIdentity(first), SemanticPathIdentity(second); got != want {
		t.Fatalf("semantic identities differ: %q != %q", got, want)
	}
}

func TestSemanticPathIdentityUsesColumnAndSymbol(t *testing.T) {
	base := &toolscontract.NodeInfo{FilePath: "main.go", StartLine: 10, StartCol: 2, QualName: "main.source"}
	columnChanged := &toolscontract.NodeInfo{FilePath: "main.go", StartLine: 10, StartCol: 3, QualName: "main.source"}
	symbolChanged := &toolscontract.NodeInfo{FilePath: "main.go", StartLine: 10, StartCol: 2, QualName: "main.other"}
	target := &toolscontract.NodeInfo{FilePath: "main.go", StartLine: 20, StartCol: 4, QualName: "main.sink"}
	basePath := []PathHop{{From: base, To: target}}

	if SemanticPathIdentity(basePath) == SemanticPathIdentity([]PathHop{{From: columnChanged, To: target}}) {
		t.Fatal("column change must change semantic identity")
	}
	if SemanticPathIdentity(basePath) == SemanticPathIdentity([]PathHop{{From: symbolChanged, To: target}}) {
		t.Fatal("symbol change must change semantic identity")
	}
}

func TestSemanticPathIdentityCollapsesAdjacentRepeatedNodes(t *testing.T) {
	source := &toolscontract.NodeInfo{ID: "source", FilePath: "main.go", StartLine: 1, QualName: "main.source"}
	target := &toolscontract.NodeInfo{ID: "target", FilePath: "main.go", StartLine: 2, QualName: "main.target"}
	compact := []PathHop{{From: source, To: target}}
	repeated := []PathHop{{From: source, To: source}, {From: source, To: target}}

	if got, want := SemanticPathIdentity(repeated), SemanticPathIdentity(compact); got != want {
		t.Fatalf("repeated adjacent node changed identity: %q != %q", got, want)
	}
}

func TestSemanticStrictPathIDIncludesEdgeKinds(t *testing.T) {
	source := &toolscontract.NodeInfo{FilePath: "main.go", StartLine: 1, QualName: "main.source"}
	target := &toolscontract.NodeInfo{FilePath: "main.go", StartLine: 2, QualName: "main.target"}
	calls := []PathHop{{From: source, Edge: &toolscontract.EdgeInfo{Kind: "calls"}, To: target}}
	spawns := []PathHop{{From: source, Edge: &toolscontract.EdgeInfo{Kind: "spawns"}, To: target}}
	if SemanticStrictPathID(calls) == SemanticStrictPathID(spawns) {
		t.Fatal("strict path IDs must differ for different edge kinds")
	}
}
