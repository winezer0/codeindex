package indexer3

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
)

func TestPhase3GraphPasses_BasicMatching(t *testing.T) {
	idx := newTestIndexer(t)
	addContractFact(idx, "provider-contract", "http::GET::/api/users", model.RoleProvider, "provider1", "srv.go")
	addContractFact(idx, "consumer-contract", "http::GET::/api/users", model.RoleConsumer, "consumer1", "cli.go")

	idx.Phase3GraphPasses()

	found := false
	for _, e := range idx.graph.AllEdges() {
		if e.Kind == basetypes.EdgeMatches && e.From == "consumer-contract" && e.To == "provider-contract" {
			found = true
			break
		}
	}
	assert.True(t, found, "should create consumer contract to provider contract match edge")
}

func TestPhase3GraphPasses_NoContractFacts(t *testing.T) {
	idx := newTestIndexer(t)

	require.NotPanics(t, func() {
		idx.Phase3GraphPasses()
	})
}

func TestPhase3GraphPasses_OrphanBinding(t *testing.T) {
	idx := newTestIndexer(t)
	addContractFact(idx, "provider-contract", "http::POST::/api/users", model.RoleProvider, "srv", "srv.go")
	addContractFact(idx, "consumer-contract", "http::POST::/api/users", model.RoleConsumer, "", "cli.go")
	idx.graph.AddNode(&basetypes.Node{ID: "target_fn", Kind: basetypes.KindFunction, Name: "PostUser"})

	require.NotPanics(t, func() {
		idx.Phase3GraphPasses()
	})
}

func TestPhase3GraphPasses_SelfPairing(t *testing.T) {
	idx := newTestIndexer(t)
	addContractFact(idx, "provider-contract", "http::GET::/self", model.RoleProvider, "same", "srv.go")
	addContractFact(idx, "consumer-contract", "http::GET::/self", model.RoleConsumer, "same", "cli.go")

	idx.Phase3GraphPasses()

	for _, e := range idx.graph.AllEdges() {
		if e.Kind == basetypes.EdgeMatches {
			assert.NotEqual(t, e.From, e.To, "should not create self-pairing edge")
		}
	}
}

func TestPhase3GraphPasses_WrapperInlining(t *testing.T) {
	idx := newTestIndexer(t)
	addContractFact(idx, "consumer-contract", "http::GET::/api/{param}", model.RoleConsumer, "wrapper", "cli.go")

	require.NotPanics(t, func() {
		idx.Phase3GraphPasses()
	})
}

func TestScanFilePaths(t *testing.T) {
	idx := newTestIndexer(t)
	idx.repoPrefix = "test"

	idx.graph.AddNode(&basetypes.Node{ID: "n1", Kind: basetypes.KindFile, FilePath: "a.go", RepoPrefix: "test"})
	idx.graph.AddNode(&basetypes.Node{ID: "n2", Kind: basetypes.KindFile, FilePath: "b.go", RepoPrefix: "test"})
	idx.graph.AddNode(&basetypes.Node{ID: "n3", Kind: basetypes.KindFile, FilePath: "a.go", RepoPrefix: "test"})

	paths := idx.scanFilePaths()
	assert.Len(t, paths, 2, "should deduplicate file paths")
}

func TestResolveDiskPath(t *testing.T) {
	idx := newTestIndexer(t)

	idx.rootPath = filepath.FromSlash("/repos/myapp")
	expected := filepath.Join(idx.rootPath, "internal/auth.go")
	assert.Equal(t, expected, idx.resolveDiskPath("internal/auth.go"))
	assert.Contains(t, idx.resolveDiskPath("internal/auth.go"), "internal")
	assert.Contains(t, idx.resolveDiskPath("internal/auth.go"), "auth.go")

	idx.rootPath = ""
	assert.Equal(t, "internal/auth.go", idx.resolveDiskPath("internal/auth.go"))
}

func addContractFact(idx *Indexer3, nodeID, contractID string, role model.Role, symbolID, filePath string) {
	idx.graph.AddNode(&basetypes.Node{
		ID:       nodeID,
		Kind:     basetypes.KindContract,
		Name:     contractID,
		FilePath: filePath,
		Meta: map[string]any{
			basetypes.MetaContractID: contractID,
			basetypes.MetaType:       string(model.ContractHTTP),
			basetypes.MetaRole:       string(role),
			basetypes.MetaContractMeta: map[string]any{
				basetypes.MetaPath:   contractPath(contractID),
				basetypes.MetaMethod: contractMethod(contractID),
			},
		},
	})
	if symbolID == "" {
		return
	}
	kind := basetypes.EdgeConsumes
	if role == model.RoleProvider {
		kind = basetypes.EdgeProvides
	}
	idx.graph.AddEdge(&basetypes.Edge{From: symbolID, To: nodeID, Kind: kind, SourceFile: filePath})
}

func contractMethod(contractID string) string {
	if contractID == "http::POST::/api/users" {
		return "POST"
	}
	return "GET"
}

func contractPath(contractID string) string {
	switch contractID {
	case "http::GET::/self":
		return "/self"
	case "http::GET::/api/{param}":
		return "/api/{param}"
	default:
		return "/api/users"
	}
}
