package parserctx

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/moduleindex"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/codeindex/precontext/projectindex"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/parser/basetypes"
)

func TestBuildUsesContextHints(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "go.mod", "module example.com/app\n\nrequire github.com/acme/lib v1.2.3\n")
	writeTestFile(t, root, "package.json", `{"dependencies":{"shared":"npm:@acme/shared-lib@1.4.0"}}`)
	writeTestFile(t, root, "tsconfig.json", `{"compilerOptions":{"baseUrl":".","paths":{"@app/*":["src/app/*"]}}}`)
	writeTestFile(t, root, "internal/service/service.go", "package service\n")
	writeTestFile(t, root, "src/app/util.ts", "export const x = 1\n")
	pkgIndex := pkgindex.NewPackageIndex()
	require.NoError(t, pkgIndex.ScanRepo(root))
	projectIndex := projectindex.New()
	require.NoError(t, projectIndex.ScanRepo(root))
	cache := tsalias.New()
	pc, err := Build(Input{
		AbsRoot:            root,
		RelPath:            "src/app/util.ts",
		Language:           basetypes.LanguageTypeScript,
		RepoPrefix:         "repo-a",
		WorkspaceID:        "ws-1",
		ModuleSpecs:        manifest.ScanRoot(root),
		PackageIndex:       pkgIndex,
		ProjectIndex:       projectIndex,
		TSAliasCache:       cache,
		RuntimeEnvironment: basetypes.RuntimeBrowser,
	})
	require.NoError(t, err)
	require.Equal(t, "repo-a", pc.Workspace.RepoPrefix)
	require.Equal(t, "ws-1", pc.Workspace.WorkspaceID)
	require.Equal(t, "example.com/app", pc.Module.ModuleName)
	require.Equal(t, "v1.2.3", pc.Module.Dependencies["github.com/acme/lib"])
	require.Equal(t, "npm:@acme/shared-lib@1.4.0", pc.Module.Dependencies["@acme/shared-lib"])
	require.True(t, pc.Module.WorkspacePkgs["example.com/app/internal/service"])
	require.True(t, pc.Module.WorkspacePkgs["src/app"])
	require.Equal(t, "src/app", pc.Module.PathAliases["@app"])
	require.Equal(t, basetypes.RuntimeBrowser, pc.Module.RuntimeEnvironment)
}
func TestBuildUsesProjectModuleIndexAsModuleAuthority(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "go.mod", "module example.com/root\n")
	writeTestFile(t, root, "services/api/go.mod", "module example.com/services/api\n\nrequire github.com/acme/lib v1.0.0\n")
	writeTestFile(t, root, "services/api/main.go", "package api\n")
	projects := projectindex.New()
	require.NoError(t, projects.ScanRepo(root))
	modules, err := moduleindex.Scan(projects)
	require.NoError(t, err)
	pc, err := Build(Input{
		AbsRoot:      root,
		RelPath:      "services/api/main.go",
		Language:     basetypes.LanguageGo,
		RepoPrefix:   "repo-a",
		WorkspaceID:  "ws-1",
		ProjectIndex: projects,
		ModuleIndex:  modules,
	})
	require.NoError(t, err)
	require.Equal(t, "services/api", pc.Workspace.ProjectID)
	require.Equal(t, filepath.Join(root, "services", "api"), pc.Module.Root)
	require.Equal(t, "example.com/services/api", pc.Module.ModuleName)
	require.Equal(t, "v1.0.0", pc.Module.Dependencies["github.com/acme/lib"])
}
func TestBuildKeepsFileLanguageWhenModuleManifestIsJavaScript(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "package.json", `{"name":"example/web"}`)
	writeTestFile(t, root, "src/app.ts", "export const app = 1\n")
	projects := projectindex.New()
	require.NoError(t, projects.ScanRepo(root))
	modules, err := moduleindex.Scan(projects)
	require.NoError(t, err)
	pc, err := Build(Input{
		AbsRoot: root, RelPath: "src/app.ts", Language: basetypes.LanguageTypeScript,
		RepoPrefix: "repo", WorkspaceID: "workspace", ProjectIndex: projects, ModuleIndex: modules,
	})
	require.NoError(t, err)
	require.Equal(t, "example/web", pc.Module.ModuleName)
	require.Equal(t, basetypes.LanguageTypeScript, pc.Module.Language)
}

func TestBuildCarriesCargoTargetIdentityIntoRustContext(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Cargo.toml", "[package]\nname = \"sample-app\"\n\n[lib]\nname = \"sample-api\"\npath = \"src/lib.rs\"\n\n[[bin]]\nname = \"sample-app\"\npath = \"src/main.rs\"\n")
	for name, source := range map[string]string{
		"src/lib.rs":           "pub fn library() {}\n",
		"src/main.rs":          "fn main() {}\n",
		"src/shared.rs":        "pub fn shared() {}\n",
		"src/bin/tool.rs":      "fn main() {}\n",
		"src/bin/tool/util.rs": "pub fn utility() {}\n",
	} {
		writeTestFile(t, root, name, source)
	}
	projects := projectindex.New()
	require.NoError(t, projects.ScanRepo(root))
	modules, err := moduleindex.Scan(projects)
	require.NoError(t, err)

	build := func(relPath string) *basetypes.ParserContext {
		t.Helper()
		pc, buildErr := Build(Input{AbsRoot: root, RelPath: relPath, Language: basetypes.LanguageRust,
			RepoPrefix: "repo", WorkspaceID: "workspace", ProjectIndex: projects, ModuleIndex: modules})
		require.NoError(t, buildErr)
		return pc
	}
	lib := build("src/lib.rs")
	bin := build("src/main.rs")
	shared := build("src/shared.rs")
	tool := build("src/bin/tool.rs")
	toolModule := build("src/bin/tool/util.rs")

	require.Equal(t, "sample_api", lib.Module.RustCrateName)
	require.Equal(t, "sample_app", bin.Module.RustCrateName)
	require.NotEqual(t, lib.Module.RustCrateTargetID, bin.Module.RustCrateTargetID)
	require.Equal(t, basetypes.RustCrateTargetResolved, lib.Module.RustCrateTargetState)
	require.Equal(t, basetypes.RustCrateTargetResolved, bin.Module.RustCrateTargetState)
	require.Equal(t, basetypes.RustCrateTargetAmbiguous, shared.Module.RustCrateTargetState)
	require.Equal(t, "sample_api", bin.Module.RustLibraryCrateName)
	require.Equal(t, lib.Module.RustCrateTargetID, bin.Module.RustLibraryTargetID)
	require.Equal(t, lib.Module.RustCrateTargetID, bin.ImportModuleID("sample_api::service"))
	require.Equal(t, bin.Module.RustCrateTargetID, bin.ImportModuleID("crate::service"))
	require.Equal(t, tool.Module.RustCrateTargetID, toolModule.Module.RustCrateTargetID)
	require.Empty(t, shared.ImportModuleID("crate::service"))
}

func TestBuildUsesDetectedModuleRuntime(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "package.json", `{"name":"example/web","browser":"dist/app.js"}`)
	writeTestFile(t, root, "src/app.ts", "fetch('/api')\n")
	projects := projectindex.New()
	require.NoError(t, projects.ScanRepo(root))
	modules, err := moduleindex.Scan(projects)
	require.NoError(t, err)
	pc, err := Build(Input{
		AbsRoot: root, RelPath: "src/app.ts", Language: basetypes.LanguageTypeScript,
		RepoPrefix: "repo", WorkspaceID: "workspace", ProjectIndex: projects, ModuleIndex: modules,
	})
	require.NoError(t, err)
	require.Equal(t, basetypes.RuntimeBrowser, pc.Module.RuntimeEnvironment)
}
func TestBuildSelectsModuleByFileLanguage(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "go.mod", "module example.com/backend\n")
	writeTestFile(t, root, "package.json", `{"name":"@example/frontend"}`)
	projects := projectindex.New()
	require.NoError(t, projects.ScanRepo(root))
	modules, err := moduleindex.Scan(projects)
	require.NoError(t, err)
	goContext, err := Build(Input{AbsRoot: root, RelPath: "main.go", Language: basetypes.LanguageGo,
		RepoPrefix: "repo", WorkspaceID: "workspace", ProjectIndex: projects, ModuleIndex: modules})
	require.NoError(t, err)
	tsContext, err := Build(Input{AbsRoot: root, RelPath: "src/app.ts", Language: basetypes.LanguageTypeScript,
		RepoPrefix: "repo", WorkspaceID: "workspace", ProjectIndex: projects, ModuleIndex: modules})
	require.NoError(t, err)
	require.Equal(t, "example.com/backend", goContext.Module.ModuleName)
	require.Equal(t, "@example/frontend", tsContext.Module.ModuleName)
	require.Equal(t, ".", goContext.Workspace.ProjectID)
	require.Equal(t, ".", tsContext.Workspace.ProjectID)
}
func TestBuildDoesNotLeakAnotherEcosystemModule(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "go.mod", "module example.com/backend\n\nrequire github.com/acme/lib v1.0.0\n")
	projects := projectindex.New()
	require.NoError(t, projects.ScanRepo(root))
	modules, err := moduleindex.Scan(projects)
	require.NoError(t, err)
	pc, err := Build(Input{AbsRoot: root, RelPath: "tool.py", Language: basetypes.LanguagePython,
		RepoPrefix: "repo", WorkspaceID: "workspace", ProjectIndex: projects, ModuleIndex: modules,
		ModuleSpecs: manifest.ScanRoot(root)})
	require.NoError(t, err)
	require.Empty(t, pc.Module.ModuleName)
	require.Empty(t, pc.Module.Dependencies)
	require.Equal(t, basetypes.LanguagePython, pc.Module.Language)
	require.Equal(t, ".", pc.Workspace.ProjectID)
}
func TestBuildDoesNotFallbackWhenModuleIndexHasNoMatchingEcosystem(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "go.mod", "module example.com/backend\n\nrequire github.com/acme/lib v1.0.0\n")
	writeTestFile(t, root, "tool.py", "import acme\n")
	pkgIndex := pkgindex.NewPackageIndex()
	require.NoError(t, pkgIndex.ScanRepo(root))
	projects := projectindex.New()
	require.NoError(t, projects.ScanRepo(root))
	modules, err := moduleindex.Scan(projects)
	require.NoError(t, err)
	pc, err := Build(Input{
		AbsRoot: root, RelPath: "tool.py", Language: basetypes.LanguagePython,
		RepoPrefix: "repo", WorkspaceID: "workspace", ProjectIndex: projects,
		ModuleIndex: modules, PackageIndex: pkgIndex,
		ModuleSpecs: manifest.ScanRoot(root),
	})
	require.NoError(t, err)
	require.Empty(t, pc.Module.ModuleName)
	require.Empty(t, pc.Module.Dependencies)
}
func writeTestFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}
