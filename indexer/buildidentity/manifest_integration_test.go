package buildidentity

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/winezer0/codeindex/precontext/projectindex"
)

func TestManifestProviderResolvesMultiProjectFixture(t *testing.T) {
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	fixture := filepath.Join(filepath.Dir(currentFile), "..", "..", "..", "vulndemo", "others", "build-identity-multi-project")
	tests := []struct {
		name, root, file, language, want string
	}{
		{name: "csharp service", root: "csharp", file: "service/Service.cs", language: "csharp", want: "workspace::repo::service::assembly::Acme.Service"},
		{name: "csharp tests", root: "csharp", file: "tests/Caller.cs", language: "csharp", want: "workspace::repo::tests::assembly::Acme.Tests"},
		{name: "kotlin service main", root: "kotlin", file: "service/src/main/kotlin/Service.kt", language: "kotlin", want: "workspace::repo::service::compilation::service-core:main"},
		{name: "kotlin service test", root: "kotlin", file: "service/src/test/kotlin/ServiceTest.kt", language: "kotlin", want: "workspace::repo::service::compilation::service-core:test"},
		{name: "kotlin tests", root: "kotlin", file: "tests/src/main/kotlin/Caller.kt", language: "kotlin", want: "workspace::repo::tests::compilation::service-tests:main"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := filepath.Join(fixture, test.root)
			projects := projectindex.New()
			if err := projects.ScanRepo(root); err != nil {
				t.Fatal(err)
			}
			project, ok := projects.LookupRelPath(test.file)
			if !ok {
				t.Fatalf("project not found for %q", test.file)
			}
			identity, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: project.ID, ProjectRoot: project.Root, Language: test.language, FilePath: test.file})
			if err != nil {
				t.Fatal(err)
			}
			got := identity.AssemblyID
			if got == "" {
				got = identity.CompilationModuleID
			}
			if got != test.want {
				t.Fatalf("identity = %q, want %q", got, test.want)
			}
		})
	}
}
