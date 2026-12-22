package indexer_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

func TestRustCargoTargetIdentityPersistsAcrossBackends(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("Cargo.toml", "[package]\nname = \"sample-app\"\nedition = \"2021\"\n\n[lib]\nname = \"sample-api\"\n\n").
		AddFile("src/lib.rs", "mod shared;\npub(crate) fn api() { shared::shared(); }\n").
		AddFile("src/main.rs", "mod shared;\nuse sample_api::api;\npub(crate) fn main() { api(); shared::shared(); }\n").
		AddFile("src/shared.rs", "pub(crate) fn shared() {}\n")
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := fixture.Write(t)
			store, databasePath := rustCargoTargetStore(t, backend)
			config := indexer.DefaultConfig()
			config.CrashIsolation, config.EnableLSP, config.EnableSemanticPhase = false, false, false
			config.MaxWorkers = 1
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(config.ParserOptions)
			idx, err := indexer.New(store, registry, config, fixtureTestLogger(t))
			require.NoError(t, err)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			assertRustCargoTargetNodes(t, store)
			assertRustCargoTargetImportBinding(t, store)

			result, err = idx.ReindexFilesContext(t.Context(), root, []string{"src/main.rs"})
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			assertRustCargoTargetNodes(t, store)
			assertRustCargoTargetImportBinding(t, store)
			require.NoError(t, idx.Close())
			if backend != "sqlite" {
				return
			}
			require.NoError(t, store.(*graph_sqlite.Store).Close())
			reopened, err := graph_sqlite.OpenReadOnlyValidated(databasePath)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, reopened.Close()) })
			assertRustCargoTargetNodes(t, reopened)
			assertRustCargoTargetImportBinding(t, reopened)
		})
	}
}

func TestRustCargoTargetManifestChangeReindexesPackageSources(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("Cargo.toml", "[package]\nname = \"sample-app\"\nedition = \"2021\"\n\n[lib]\nname = \"sample-api\"\n").
		AddFile("src/lib.rs", "pub(crate) fn api() {}\n").
		AddFile("src/main.rs", "pub(crate) fn main() {}\n").
		AddFile("src/shared.rs", "pub(crate) fn shared() {}\n").
		AddFile("crates/api.rs", "pub(crate) fn api() {}\n")

	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := fixture.Write(t)
			store, _ := rustCargoTargetStore(t, backend)
			idx := newRustCargoTargetIndexer(t, store)
			_, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)

			oldLibrary := rustFunctionNode(t, store, "src/lib.rs", "api")
			require.Equal(t, "lib\x00sample_api\x00src/lib.rs", oldLibrary.Meta[basetypes.MetaRustTargetID])

			manifest := "[package]\nname = \"sample-app\"\nedition = \"2021\"\nautobins = false\n\n[lib]\nname = \"renamed-api\"\npath = \"crates/api.rs\"\n"
			require.NoError(t, os.WriteFile(filepath.Join(root, "Cargo.toml"), []byte(manifest), 0o600))
			result, err := idx.ReindexFilesContext(t.Context(), root, []string{"Cargo.toml"})
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)

			newLibrary := rustFunctionNode(t, store, "crates/api.rs", "api")
			require.Equal(t, "lib\x00renamed_api\x00crates/api.rs", newLibrary.Meta[basetypes.MetaRustTargetID])
			require.Equal(t, string(basetypes.RustCrateTargetResolved), newLibrary.Meta[basetypes.MetaRustTargetState])
			require.NotEqual(t, oldLibrary.UnitID, newLibrary.UnitID)
			require.Equal(t, string(basetypes.RustCrateTargetUnknown), rustFunctionNode(t, store, "src/lib.rs", "api").Meta[basetypes.MetaRustTargetState])
			require.Equal(t, string(basetypes.RustCrateTargetUnknown), rustFunctionNode(t, store, "src/main.rs", "main").Meta[basetypes.MetaRustTargetState])
			require.NoError(t, idx.Close())
		})
	}
}

func TestRustCargoManifestMtimeTriggersCurrentFileReindex(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("Cargo.toml", "[package]\nname = \"sample-app\"\nedition = \"2021\"\n\n[lib]\nname = \"sample-api\"\n").
		AddFile("src/lib.rs", "pub(crate) fn api() {}\n")

	root := fixture.Write(t)
	store, _ := rustCargoTargetStore(t, "sqlite")
	idx := newRustCargoTargetIndexer(t, store)
	_, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)

	manifestPath := filepath.Join(root, "Cargo.toml")
	manifest := "[package]\nname = \"sample-app\"\nedition = \"2021\"\n\n[lib]\nname = \"sample-contract\"\n"
	require.NoError(t, os.WriteFile(manifestPath, []byte(manifest), 0o600))
	stamp := time.Now().Add(30 * time.Second)
	require.NoError(t, os.Chtimes(manifestPath, stamp, stamp))

	result, err := idx.ReindexCurrentFilesContext(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, result.FailedFiles)
	library := rustFunctionNode(t, store, "src/lib.rs", "api")
	require.Equal(t, "lib\x00sample_contract\x00src/lib.rs", library.Meta[basetypes.MetaRustTargetID])
	require.NoError(t, idx.Close())
}

func rustCargoTargetStore(t *testing.T, backend string) (graph_store.ContextGraphWriter, string) {
	t.Helper()
	if backend == "memory" {
		return graph_memory.New(), ""
	}
	databasePath := filepath.Join(t.TempDir(), "rust-targets.sqlite")
	store, err := graph_sqlite.Open(databasePath)
	require.NoError(t, err)
	t.Cleanup(func() {
		if store != nil {
			_ = store.Close()
		}
	})
	return store, databasePath
}

func newRustCargoTargetIndexer(t *testing.T, store graph_store.ContextGraphWriter) *indexer.Indexer {
	t.Helper()
	config := indexer.DefaultConfig()
	config.CrashIsolation, config.EnableLSP, config.EnableSemanticPhase = false, false, false
	config.MaxWorkers = 1
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(config.ParserOptions)
	idx, err := indexer.New(store, registry, config, fixtureTestLogger(t))
	require.NoError(t, err)
	return idx
}

func rustFunctionNode(t *testing.T, store graph_store.ContextGraphWriter, filePath, name string) *basetypes.Node {
	t.Helper()
	for _, node := range graph_testutil.FileNodes(t, t.Context(), store, filePath) {
		if node.Language == basetypes.LanguageRust && node.Name == name {
			return node
		}
	}
	t.Fatalf("Rust function %s in %s was not found", name, filePath)
	return nil
}

func assertRustCargoTargetNodes(t *testing.T, store graph_store.ContextGraphWriter) {
	t.Helper()
	var library, binary, shared *basetypes.Node
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		if node.Language != basetypes.LanguageRust {
			continue
		}
		switch {
		case node.FilePath == "src/lib.rs" && node.Name == "api":
			library = node
		case node.FilePath == "src/main.rs" && node.Name == "main":
			binary = node
		case node.FilePath == "src/shared.rs" && node.Name == "shared":
			shared = node
		}
	}
	require.NotNil(t, library)
	require.NotNil(t, binary)
	require.NotNil(t, shared)
	require.Equal(t, "sample_api", library.PkgName)
	require.Equal(t, "sample_app", binary.PkgName)
	require.NotEqual(t, library.UnitID, binary.UnitID)
	require.NotEqual(t, rustCrateScopeIdentity(library), rustCrateScopeIdentity(binary))
	require.Equal(t, string(basetypes.AccessScopeStateIncomplete), string(shared.AccessScopeState))
}

func rustCrateScopeIdentity(node *basetypes.Node) string {
	for _, boundary := range node.AccessScopes {
		if boundary.Scope == basetypes.AccessScopeCrate {
			return boundary.Identity
		}
	}
	return ""
}

func assertRustCargoTargetImportBinding(t *testing.T, store graph_store.ContextGraphWriter) {
	t.Helper()
	reader, ok := store.(graph_store.ScopedImportBindingReader)
	require.True(t, ok)
	var main *basetypes.Node
	for _, node := range graph_testutil.FileNodes(t, t.Context(), store, "src/main.rs") {
		main = node
		break
	}
	require.NotNil(t, main)
	bindings, err := reader.ListImportBindingsInScopeContext(t.Context(), scope.CodeScope{
		WorkspaceID: main.WorkspaceID, RepoPrefix: main.RepoPrefix,
		ProjectID: main.ProjectID, ScopeID: main.ScopeID,
	}, "src/main.rs")
	require.NoError(t, err)
	var libraryImport *graph_store.ImportBinding
	for index := range bindings {
		if bindings[index].ImportPath == "sample_api" {
			libraryImport = &bindings[index]
			break
		}
	}
	require.NotNil(t, libraryImport)
	require.Equal(t, "lib\x00sample_api\x00src/lib.rs", libraryImport.UnitHint.ModuleID)
}
