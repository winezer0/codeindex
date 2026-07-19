package indexer3

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
)

func TestPhase3GraphPasses_BasicMatching(t *testing.T) {
	idx := newTestIndexer(t)
	addContractFact(idx, "provider-contract", "http::GET::/api/users", contracts3.RoleProvider, "provider1", "srv.go")
	addContractFact(idx, "consumer-contract", "http::GET::/api/users", contracts3.RoleConsumer, "consumer1", "cli.go")

	idx.Phase3GraphPasses()

	found := false
	for _, e := range idx.graph.AllEdges() {
		if e.Kind == basetypes.EdgeProvides && e.From == "provider1" && e.To == "consumer1" {
			found = true
			break
		}
	}
	assert.True(t, found, "should create provider to consumer edge")
}

func TestPhase3GraphPasses_NoContractFacts(t *testing.T) {
	idx := newTestIndexer(t)

	require.NotPanics(t, func() {
		idx.Phase3GraphPasses()
	})
}

func TestPhase3GraphPasses_OrphanBinding(t *testing.T) {
	idx := newTestIndexer(t)
	addContractFact(idx, "provider-contract", "http::POST::/api/users", contracts3.RoleProvider, "srv", "srv.go")
	addContractFact(idx, "consumer-contract", "http::POST::/api/users", contracts3.RoleConsumer, "", "cli.go")
	idx.graph.AddNode(&basetypes.Node{ID: "target_fn", Kind: basetypes.KindFunction, Name: "PostUser"})

	require.NotPanics(t, func() {
		idx.Phase3GraphPasses()
	})
}

func TestPhase3GraphPasses_SelfPairing(t *testing.T) {
	idx := newTestIndexer(t)
	addContractFact(idx, "provider-contract", "http::GET::/self", contracts3.RoleProvider, "same", "srv.go")
	addContractFact(idx, "consumer-contract", "http::GET::/self", contracts3.RoleConsumer, "same", "cli.go")

	idx.Phase3GraphPasses()

	for _, e := range idx.graph.AllEdges() {
		if e.Kind == basetypes.EdgeProvides {
			assert.NotEqual(t, e.From, e.To, "should not create self-pairing edge")
		}
	}
}

func TestPhase3GraphPasses_WrapperInlining(t *testing.T) {
	idx := newTestIndexer(t)
	addContractFact(idx, "consumer-contract", "http::GET::/api/{param}", contracts3.RoleConsumer, "wrapper", "cli.go")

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

func addContractFact(idx *Indexer3, nodeID, contractID string, role contracts3.Role, symbolID, filePath string) {
	idx.graph.AddNode(&basetypes.Node{
		ID:       nodeID,
		Kind:     basetypes.KindContract,
		Name:     contractID,
		FilePath: filePath,
		Meta: map[string]any{
			basetypes.MetaContractID: contractID,
			basetypes.MetaType:       string(contracts3.ContractHTTP),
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
	if role == contracts3.RoleProvider {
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
