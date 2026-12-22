package moduleindex

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/precontext/projectindex"
	"github.com/winezer0/parser/basetypes"
)

func TestScanDetectsNPMRuntimeCapabilities(t *testing.T) {
	tests := []struct {
		name        string
		packageJSON string
		tsconfig    string
		want        basetypes.RuntimeEnvironment
	}{
		{name: "unknown", packageJSON: `{"name":"app"}`},
		{name: "browser manifest", packageJSON: `{"name":"app","browser":"dist/browser.js"}`, want: basetypes.RuntimeBrowser},
		{name: "disabled browser", packageJSON: `{"name":"app","browser":false}`},
		{name: "empty browser map", packageJSON: `{"name":"app","browser":{}}`},
		{name: "node engine", packageJSON: `{"name":"app","engines":{"node":">=20"}}`, want: basetypes.RuntimeNode},
		{name: "browser compiler", packageJSON: `{"name":"app"}`, tsconfig: `{"compilerOptions":{"lib":["ES2022","DOM"]}}`, want: basetypes.RuntimeBrowser},
		{name: "combined compiler", packageJSON: `{"name":"app","engines":{"node":">=20"}}`, tsconfig: `{"compilerOptions":{"lib":["DOM"],"types":["node"]}}`, want: basetypes.RuntimeBrowserNode},
		{name: "jsonc compiler", packageJSON: `{"name":"app"}`, tsconfig: "{\n// browser target\n\"compilerOptions\": {\"lib\": [\"ES2022\", \"DOM\",],},\n}", want: basetypes.RuntimeBrowser},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeModuleFile(t, root, "package.json", test.packageJSON)
			if test.tsconfig != "" {
				writeModuleFile(t, root, "tsconfig.json", test.tsconfig)
			}
			projects := projectindex.New()
			if err := projects.ScanRepo(root); err != nil {
				t.Fatal(err)
			}
			modules, err := Scan(projects)
			if err != nil {
				t.Fatal(err)
			}
			module, ok := modules.LookupRelPath("src/index.ts", "typescript")
			if !ok || module.Runtime != test.want {
				t.Fatalf("runtime = %q, want %q, found = %v", module.Runtime, test.want, ok)
			}
		})
	}
}

func TestScanDetectsRuntimeFromStandaloneTypeScriptConfig(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "tsconfig.json", `{"compilerOptions":{"lib":["DOM"]}}`)
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	module, ok := modules.LookupRelPath("src/index.ts", basetypes.LanguageTypeScript)
	if !ok || module.ManifestPath != "tsconfig.json" || module.Runtime != basetypes.RuntimeBrowser {
		t.Fatalf("module = %#v, found = %v", module, ok)
	}
}

func TestScanDetectsInheritedTypeScriptRuntime(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  basetypes.RuntimeEnvironment
	}{
		{name: "relative inheritance", files: map[string]string{
			"tsconfig.base.json": `{"compilerOptions":{"lib":["DOM"]}}`,
			"tsconfig.json":      `{"extends":"./tsconfig.base","compilerOptions":{"types":["node"]}}`,
		}, want: basetypes.RuntimeBrowserNode},
		{name: "child override", files: map[string]string{
			"tsconfig.base.json": `{"compilerOptions":{"lib":["DOM"]}}`,
			"tsconfig.json":      `{"extends":"./tsconfig.base","compilerOptions":{"lib":[]}}`,
		}},
		{name: "package inheritance", files: map[string]string{
			"node_modules/@config/node/tsconfig.json": `{"compilerOptions":{"types":["node"]}}`,
			"tsconfig.json": `{"extends":"@config/node/tsconfig.json"}`,
		}, want: basetypes.RuntimeNode},
		{name: "cycle remains bounded", files: map[string]string{
			"tsconfig.base.json": `{"extends":"./tsconfig.json"}`,
			"tsconfig.json":      `{"extends":"./tsconfig.base","compilerOptions":{"lib":["DOM"]}}`,
		}, want: basetypes.RuntimeBrowser},
		{name: "multiple inheritance", files: map[string]string{
			"browser.json":  `{"compilerOptions":{"lib":["DOM"]}}`,
			"node.json":     `{"compilerOptions":{"types":["node"]}}`,
			"tsconfig.json": `{"extends":["./browser.json","./node.json"]}`,
		}, want: basetypes.RuntimeBrowserNode},
		{name: "nearest node modules", files: map[string]string{
			"configs/node_modules/@config/runtime/tsconfig.json": `{"compilerOptions":{"types":["node"]}}`,
			"configs/base.json": `{"extends":"@config/runtime"}`,
			"tsconfig.json":     `{"extends":"./configs/base.json"}`,
		}, want: basetypes.RuntimeNode},
		{name: "package config entry", files: map[string]string{
			"node_modules/@config/runtime/package.json":      `{"tsconfig":"configs/base.json"}`,
			"node_modules/@config/runtime/configs/base.json": `{"compilerOptions":{"lib":["DOM"]}}`,
			"tsconfig.json": `{"extends":"@config/runtime"}`,
		}, want: basetypes.RuntimeBrowser},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			for name, content := range test.files {
				writeModuleFile(t, root, name, content)
			}
			if got := detectNPMRuntime(root, nil); got != test.want {
				t.Fatalf("detectNPMRuntime() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestScanDetectsRuntimeFromJSConfig(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "jsconfig.json", `{"compilerOptions":{"lib":["DOM"]}}`)
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	module, ok := modules.LookupRelPath("src/index.js", basetypes.LanguageJavaScript)
	if !ok || module.ManifestPath != "jsconfig.json" || module.Runtime != basetypes.RuntimeBrowser {
		t.Fatalf("module = %#v, found = %v", module, ok)
	}
}

func TestScanResolvesNestedProjectModules(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "go.mod", "module root.example\n")
	writeModuleFile(t, root, "services/api/go.mod", "module example.com/services/api\n")
	writeModuleFile(t, root, "tools/api/package.json", `{"name":"@example/tools-api"}`)
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	service, ok := modules.LookupRelPath("services/api/main.go", "go")
	if !ok || service.ProjectID != "services/api" || service.Name != "example.com/services/api" {
		t.Fatalf("service module = %#v, found = %v", service, ok)
	}
	tools, ok := modules.LookupRelPath("tools/api/index.ts", "typescript")
	if !ok || tools.ProjectID != "tools/api" || tools.Name != "@example/tools-api" {
		t.Fatalf("tools module = %#v, found = %v", tools, ok)
	}
}
func TestScanPreservesPackageAliases(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "package.json", `{"dependencies":{"shared":"npm:@example/shared@1.0.0"}}`)
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	module, ok := modules.LookupRelPath("src/index.ts", "typescript")
	if !ok || module.Aliases["shared"] != "@example/shared" {
		t.Fatalf("module aliases = %#v, found = %v", module.Aliases, ok)
	}
}
func TestLookupRelPathFallsBackToRootProject(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "services/api/go.mod", "module example.com/services/api\n")
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	_, ok := modules.LookupRelPath("README.md", "go")
	if ok {
		t.Fatal("LookupRelPath() found a root Go module without a root manifest")
	}
}
func TestScanDetectsSupportedLanguageModuleContexts(t *testing.T) {
	tests := []struct {
		name, manifest, content, source, wantName, wantLanguage string
	}{
		{"go", "go.mod", "module example/go\n", "src\\main.go", "example/go", "go"},
		{"javascript", "package.json", `{"name":"@example/app"}`, "src\\index.ts", "@example/app", "javascript"},
		{"rust", "Cargo.toml", "[package]\nname = \"example-rs\"\n", "src\\lib.rs", "example-rs", "rust"},
		{"python", "pyproject.toml", "[project]\nname = \"example-py\"\n", "src\\main.py", "example-py", "python"},
		{"java", "pom.xml", "<project><artifactId>example-java</artifactId></project>", "src\\Main.java", "example-java", "java"},
		{"php", "composer.json", `{"name":"example/php"}`, "src\\Main.php", "example/php", "php"},
		{"gradle", "build.gradle", `rootProject.name = "example-gradle"`, "src\\Main.java", "example-gradle", "java"},
		{"kotlin", "build.gradle.kts", `rootProject.name = "example-kotlin"`, "src\\Main.kt", "example-kotlin", "kotlin"},
		{"ruby", "Gemfile", "spec.name = \"example-gem\"\ngem \"rails\", \"~> 7.0\"\n", "lib\\example.rb", "example-gem", "ruby"},
		{"elixir", "mix.exs", "def project, do: [app: :example_app]\n", "lib\\example.ex", "example_app", "elixir"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeModuleFile(t, root, tc.manifest, tc.content)
			projects := projectindex.New()
			if err := projects.ScanRepo(root); err != nil {
				t.Fatal(err)
			}
			modules, err := Scan(projects)
			if err != nil {
				t.Fatal(err)
			}
			module, ok := modules.LookupRelPath(tc.source, tc.wantLanguage)
			if !ok || module.Name != tc.wantName || module.ProjectID != "." {
				t.Fatalf("module = %#v, found = %v", module, ok)
			}
		})
	}
}

func TestScanBuildsCargoTargetIdentityIndex(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"Cargo.toml":               "[package]\nname = \"sample-app\"\nedition = \"2021\"\n\n[lib]\nname = \"sample-api\"\npath = \"src/lib.rs\"\n\n[[bin]]\nname = \"sample-app\"\npath = \"src/main.rs\"\n",
		"src/lib.rs":               "pub fn library() {}\n",
		"src/main.rs":              "fn main() {}\n",
		"src/shared.rs":            "pub fn shared() {}\n",
		"src/bin/worker.rs":        "fn main() {}\n",
		"src/bin/worker/helper.rs": "pub fn helper() {}\n",
		"examples/demo.rs":         "fn main() {}\n",
		"examples/auto.rs":         "fn main() {}\n",
		"build.rs":                 "fn main() {}\n",
	} {
		writeModuleFile(t, root, name, content)
	}
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	module, ok := modules.LookupRelPath("src/lib.rs", basetypes.LanguageRust)
	if !ok {
		t.Fatal("Cargo module not found")
	}
	if module.RustLibraryCrateName != "sample_api" || module.RustLibraryTargetID == "" {
		t.Fatalf("library identity = %q / %q", module.RustLibraryCrateName, module.RustLibraryTargetID)
	}
	for _, test := range []struct {
		path, name, kind string
		state            basetypes.RustCrateTargetState
	}{
		{path: "src/lib.rs", name: "sample_api", kind: "lib", state: basetypes.RustCrateTargetResolved},
		{path: "src/main.rs", name: "sample_app", kind: "bin", state: basetypes.RustCrateTargetResolved},
		{path: "src/shared.rs", state: basetypes.RustCrateTargetAmbiguous},
		{path: "src/bin/worker.rs", name: "worker", kind: "bin", state: basetypes.RustCrateTargetResolved},
		{path: "src/bin/worker/helper.rs", name: "worker", kind: "bin", state: basetypes.RustCrateTargetResolved},
		{path: "examples/demo.rs", name: "demo", kind: "example", state: basetypes.RustCrateTargetResolved},
		{path: "examples/auto.rs", name: "auto", kind: "example", state: basetypes.RustCrateTargetResolved},
		{path: "build.rs", name: "build_script", kind: "build-script", state: basetypes.RustCrateTargetResolved},
		{path: "generated/entry.rs", state: basetypes.RustCrateTargetUnknown},
	} {
		t.Run(test.path, func(t *testing.T) {
			target, state := module.RustTargetForPath(test.path)
			if state != test.state || target.CrateName != test.name || target.Kind != test.kind {
				t.Fatalf("target = %#v, state = %q; want name=%q kind=%q state=%q", target, state, test.name, test.kind, test.state)
			}
		})
	}
}

func TestScanHonorsCargoTargetDiscoverySettings(t *testing.T) {
	tests := []struct {
		name      string
		manifest  string
		files     []string
		path      string
		wantState basetypes.RustCrateTargetState
		wantKind  string
		wantRoot  string
	}{
		{
			name:     "default edition 2015 with manual target disables implicit targets",
			manifest: "[package]\nname = \"sample-app\"\n\n[lib]\npath = \"src/lib.rs\"\n",
			files:    []string{"src/lib.rs", "src/main.rs", "examples/demo.rs", "tests/check.rs", "benches/speed.rs", "build.rs"},
			path:     "examples/demo.rs", wantState: basetypes.RustCrateTargetUnknown,
		},
		{
			name:     "edition 2015 explicit opt-in enables automatic target",
			manifest: "[package]\nname = \"sample-app\"\nedition = \"2015\"\nautobins = true\n\n[lib]\npath = \"src/lib.rs\"\n",
			files:    []string{"src/lib.rs", "src/main.rs"},
			path:     "src/main.rs", wantState: basetypes.RustCrateTargetResolved, wantKind: "bin", wantRoot: "src/main.rs",
		},
		{
			name:     "autolib false disables inferred library",
			manifest: "[package]\nname = \"sample-app\"\nedition = \"2021\"\nautolib = false\n",
			files:    []string{"src/lib.rs"},
			path:     "src/lib.rs", wantState: basetypes.RustCrateTargetUnknown,
		},
		{
			name:     "custom build path",
			manifest: "[package]\nname = \"sample-app\"\nedition = \"2021\"\nbuild = \"scripts/build.rs\"\n",
			files:    []string{"build.rs", "scripts/build.rs"},
			path:     "scripts/build.rs", wantState: basetypes.RustCrateTargetResolved, wantKind: "build-script", wantRoot: "scripts/build.rs",
		},
		{
			name:     "build false disables implicit script",
			manifest: "[package]\nname = \"sample-app\"\nedition = \"2021\"\nbuild = false\n",
			files:    []string{"build.rs"},
			path:     "build.rs", wantState: basetypes.RustCrateTargetUnknown,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeModuleFile(t, root, "Cargo.toml", test.manifest)
			for _, file := range test.files {
				writeModuleFile(t, root, file, "fn main() {}\n")
			}
			projects := projectindex.New()
			if err := projects.ScanRepo(root); err != nil {
				t.Fatal(err)
			}
			modules, err := Scan(projects)
			if err != nil {
				t.Fatal(err)
			}
			module, ok := modules.LookupRelPath(test.path, basetypes.LanguageRust)
			if !ok {
				t.Fatal("Cargo module not found")
			}
			target, state := module.RustTargetForPath(test.path)
			if state != test.wantState || target.Kind != test.wantKind || target.RootPath != test.wantRoot {
				t.Fatalf("target = %#v, state = %q; want kind=%q root=%q state=%q", target, state, test.wantKind, test.wantRoot, test.wantState)
			}
		})
	}
}

func TestScanBuildsCargoTargetsForWorkspaceMembers(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"Cargo.toml":             "[workspace]\nmembers = [\"crates/api\", \"crates/cli\"]\n",
		"crates/api/Cargo.toml":  "[package]\nname = \"api-package\"\n\n[lib]\nname = \"api-crate\"\n",
		"crates/api/src/lib.rs":  "pub fn api() {}\n",
		"crates/cli/Cargo.toml":  "[package]\nname = \"cli-package\"\n\n[[bin]]\nname = \"cli-tool\"\npath = \"src/main.rs\"\n",
		"crates/cli/src/main.rs": "fn main() {}\n",
	} {
		writeModuleFile(t, root, name, content)
	}
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	api, ok := modules.LookupRelPath("crates/api/src/lib.rs", basetypes.LanguageRust)
	if !ok {
		t.Fatal("workspace API Cargo module not found")
	}
	cli, ok := modules.LookupRelPath("crates/cli/src/main.rs", basetypes.LanguageRust)
	if !ok {
		t.Fatal("workspace CLI Cargo module not found")
	}
	apiTarget, apiState := api.RustTargetForPath("crates/api/src/lib.rs")
	cliTarget, cliState := cli.RustTargetForPath("crates/cli/src/main.rs")
	if api.ProjectID != "crates/api" || apiTarget.CrateName != "api_crate" || apiState != basetypes.RustCrateTargetResolved {
		t.Fatalf("API target = %#v, module = %#v, state = %q", apiTarget, api, apiState)
	}
	if cli.ProjectID != "crates/cli" || cliTarget.CrateName != "cli_tool" || cliState != basetypes.RustCrateTargetResolved {
		t.Fatalf("CLI target = %#v, module = %#v, state = %q", cliTarget, cli, cliState)
	}
}

func BenchmarkRustTargetForPath(b *testing.B) {
	targets := make([]basetypes.RustCrateTarget, 512)
	for index := range targets {
		rootPath := filepath.ToSlash(filepath.Join("src", "bin", fmt.Sprintf("worker-%03d.rs", index)))
		targets[index] = basetypes.RustCrateTarget{Identity: fmt.Sprintf("bin\x00worker_%03d\x00%s", index, rootPath), CrateName: fmt.Sprintf("worker_%03d", index), Kind: "bin", RootPath: rootPath}
	}
	module := Module{Ecosystem: EcosystemCargo, RelRoot: ".", rustTargetIndex: newRustCrateTargetIndex(".", targets)}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = module.RustTargetForPath("src/bin/worker-511.rs")
	}
}
func TestScanPreservesModulesForMultipleEcosystemsInOneProject(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "go.mod", "module example.com/backend\n\nrequire github.com/acme/lib v1.0.0\n")
	writeModuleFile(t, root, "package.json", `{"name":"@example/frontend","dependencies":{"react":"18.0.0"}}`)
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	goModule, ok := modules.LookupRelPath("main.go", "go")
	if !ok || goModule.Name != "example.com/backend" || goModule.Ecosystem != "go" || len(goModule.Dependencies) != 1 {
		t.Fatalf("Go module = %#v, found = %v", goModule, ok)
	}
	npmModule, ok := modules.LookupRelPath("src/app.ts", "typescript")
	if !ok || npmModule.Name != "@example/frontend" || npmModule.Ecosystem != "npm" || len(npmModule.Dependencies) != 1 {
		t.Fatalf("npm module = %#v, found = %v", npmModule, ok)
	}
}
func TestScanKeepsFirstManifestForSameEcosystem(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "pom.xml", "<project><artifactId>maven-app</artifactId><dependencies><dependency><groupId>maven</groupId><artifactId>only</artifactId><version>1</version></dependency></dependencies></project>")
	writeModuleFile(t, root, "build.gradle", "rootProject.name = \"gradle-app\"\ndependencies {\n    implementation 'gradle:only:2'\n}")
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	module, ok := modules.LookupRelPath("src/Main.java", "java")
	if !ok || module.ManifestPath != "build.gradle" || module.Name != "gradle-app" || len(module.Dependencies) != 1 || module.Dependencies[0].Path != "gradle:only" {
		t.Fatalf("Java module = %#v, found = %v", module, ok)
	}
}
func TestScanSupportsSetupPyWithRequirements(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "setup.py", `from setuptools import setup; setup(name="legacy-app")`)
	writeModuleFile(t, root, "requirements.txt", "requests==2.32.0\n")
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	module, ok := modules.LookupRelPath("app.py", "python")
	if !ok || module.Name != "legacy-app" || len(module.Dependencies) != 1 || module.Dependencies[0].Path != "requests" {
		t.Fatalf("Python module = %#v, found = %v", module, ok)
	}
}
func TestScanRejectsInvalidStructuredManifest(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "package.json", `{invalid`)
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(projects); err == nil {
		t.Fatal("Scan() succeeded with invalid package.json")
	}
}
func TestModulesForProjectReturnsStableEcosystemOrder(t *testing.T) {
	root := t.TempDir()
	writeModuleFile(t, root, "go.mod", "module example.com/backend\n")
	writeModuleFile(t, root, "package.json", `{"name":"frontend"}`)
	projects := projectindex.New()
	if err := projects.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	modules, err := Scan(projects)
	if err != nil {
		t.Fatal(err)
	}
	got := modules.ModulesForProject(".")
	if len(got) != 2 || got[0].Ecosystem != "go" || got[1].Ecosystem != "npm" {
		t.Fatalf("ModulesForProject() = %#v", got)
	}
}
func writeModuleFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
