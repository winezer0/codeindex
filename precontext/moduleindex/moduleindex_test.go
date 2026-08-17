package moduleindex

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/precontext/projectindex"
)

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

	service, ok := modules.LookupRelPath("services/api/main.go")
	if !ok || service.ProjectID != "services/api" || service.Name != "example.com/services/api" || service.Language != "go" {
		t.Fatalf("service module = %#v, found = %v", service, ok)
	}
	tools, ok := modules.LookupRelPath("tools/api/index.ts")
	if !ok || tools.ProjectID != "tools/api" || tools.Name != "@example/tools-api" || tools.Language != "javascript" {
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
	module, ok := modules.LookupRelPath("src/index.ts")
	if !ok || module.Aliases["shared"] != "@example/shared" {
		t.Fatalf("module aliases = %#v, found = %v", module.Aliases, ok)
	}
}

func TestLookupRelPathReturnsNoModuleOutsideProjects(t *testing.T) {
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
	if _, ok := modules.LookupRelPath("README.md"); ok {
		t.Fatal("LookupRelPath() found a module outside project roots")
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
			module, ok := modules.LookupRelPath(tc.source)
			if !ok || module.Name != tc.wantName || module.Language != tc.wantLanguage || module.ProjectID != "." {
				t.Fatalf("module = %#v, found = %v", module, ok)
			}
		})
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
