package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptIndexSignaturesPersistExactOwners checks Phase 1–3 member endpoints.
func TestTypeScriptIndexSignaturesPersistExactOwners(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	owners := map[string]string{}
	fields := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "IndexSignatures.ts") {
			continue
		}
		if node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindField && node.Meta[basetypes.MetaIsIndexSig] == true {
			owner, _ := node.Meta[basetypes.MetaReceiver].(string)
			fields[node.ID] = owner
		}
	}
	seen := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeMemberOf {
			continue
		}
		owner := fields[edge.From]
		if owner != "" && edge.To == owners[owner] {
			seen[owner] = true
		}
	}
	for _, owner := range []string{"Left", "Right", "Named"} {
		if !seen[owner] {
			t.Errorf("missing persisted index signature owner %s", owner)
		}
	}
}

// TestTypeScriptParameterPropertiesPersistNearestClass checks scoped member edges.
func TestTypeScriptParameterPropertiesPersistNearestClass(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	owners := map[int]string{}
	fields := map[string]int{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "IndexSignatures.ts") {
			continue
		}
		if node.Kind == basetypes.KindType && node.Name == "Box" {
			owners[node.StartLine] = node.ID
		}
		if node.Kind == basetypes.KindField && node.Meta[basetypes.MetaIsConstructorParam] == true && node.Name == "value" {
			fields[node.ID] = node.StartLine
		}
	}
	seen := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeMemberOf {
			continue
		}
		line := fields[edge.From]
		if line != 0 && edge.To == owners[line] {
			seen[line] = true
		}
	}
	if len(seen) != 2 || len(owners) != 2 {
		t.Fatalf("parameter property owners=%v edges=%v, want two exact bindings", owners, seen)
	}
}

// TestTypeScriptSameNameClassMembersPersistExactOwners checks method and field identity.
func TestTypeScriptSameNameClassMembersPersistExactOwners(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	owners := map[int]string{}
	members := map[string]int{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "IndexSignatures.ts") {
			continue
		}
		if node.Kind == basetypes.KindType && node.Name == "Shared" {
			owners[node.StartLine] = node.ID
		}
		if (node.Kind == basetypes.KindMethod && node.Name == "run") || (node.Kind == basetypes.KindField && node.Name == "value" && node.Meta[basetypes.MetaIsConstructorParam] != true) {
			members[node.ID] = node.StartLine
		}
	}
	seen := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeMemberOf {
			continue
		}
		line := members[edge.From]
		if line != 0 && edge.To == owners[line] {
			seen[edge.From] = true
		}
	}
	if len(owners) != 2 || len(seen) != 4 {
		t.Fatalf("same-name owners=%v exact members=%v, want two owners and four members", owners, seen)
	}
}

// TestTypeScriptInterfacePropertyPersistsExactOwner checks its member endpoint.
func TestTypeScriptInterfacePropertyPersistsExactOwner(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var ownerID, fieldID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "IndexSignatures.ts") {
			continue
		}
		if node.Kind == basetypes.KindInterface && node.Name == "Named" {
			ownerID = node.ID
		}
		if node.Kind == basetypes.KindField && node.Name == "title" && node.Meta[basetypes.MetaIsInterface] == true {
			fieldID = node.ID
		}
	}
	if ownerID == "" || fieldID == "" {
		t.Fatalf("missing interface or title node: owner=%q field=%q", ownerID, fieldID)
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeMemberOf && edge.From == fieldID && edge.To == ownerID {
			return
		}
	}
	t.Fatal("title member_of does not target the emitted Named interface")
}
