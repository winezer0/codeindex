package buildidentity

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestProviderFuncNormalizesIdentity(t *testing.T) {
	expected := errors.New("provider failed")
	provider := ProviderFunc(func(request Request) (Identity, error) {
		if request.Language != "csharp" || request.ProjectID != "service" {
			t.Fatalf("request = %+v", request)
		}
		return Identity{AssemblyID: "  assembly  ", CompilationModuleID: " compilation "}, nil
	})
	identity, err := provider.Resolve(Request{Language: "csharp", ProjectID: "service"})
	if err != nil {
		t.Fatal(err)
	}
	identity.Identity = identity.Identity.Normalize()
	if identity.AssemblyID != "assembly" || identity.CompilationModuleID != "compilation" {
		t.Fatalf("identity = %+v", identity)
	}
	if _, err := ProviderFunc(func(Request) (Identity, error) { return Identity{}, expected }).Resolve(Request{}); !errors.Is(err, expected) {
		t.Fatalf("error = %v", err)
	}
	identity, err = ProviderFunc(nil).Resolve(Request{})
	if err != nil || identity.Identity != (Identity{}) || identity.Status != "" {
		t.Fatalf("nil provider result = %+v, %v", identity, err)
	}
}

func TestIdentityValidateForRejectsWrongProjectAndKind(t *testing.T) {
	request := Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "service"}
	valid, err := BuildAssemblyID(request, "Acme.Service")
	if err != nil {
		t.Fatal(err)
	}
	if err := (Identity{AssemblyID: valid}).ValidateFor(request); err != nil {
		t.Fatal(err)
	}
	for _, identity := range []Identity{
		{AssemblyID: "workspace::repo::other::assembly::Acme.Service"},
		{AssemblyID: "workspace::repo::service::compilation::Acme.Service"},
		{CompilationModuleID: "workspace::repo::service::compilation::"},
	} {
		if err := identity.ValidateFor(request); !errors.Is(err, ErrIdentityInvalid) {
			t.Fatalf("identity %+v error = %v", identity, err)
		}
	}
}

func TestResolutionValidateForRejectsInconsistentOutcomes(t *testing.T) {
	request := Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "service"}
	assembly, err := BuildAssemblyID(request, "Service")
	if err != nil {
		t.Fatal(err)
	}
	valid := Resolution{Identity: Identity{AssemblyID: assembly}, FriendAssemblyIDs: []string{" workspace::repo::tests::assembly::Tests ", "workspace::repo::tests::assembly::Tests"}, Status: ResolutionResolved}.Normalize()
	if err := valid.ValidateFor(request); err != nil || len(valid.FriendAssemblyIDs) != 1 {
		t.Fatalf("valid resolution = %+v, error = %v", valid, err)
	}
	for _, resolution := range []Resolution{
		{Identity: Identity{AssemblyID: assembly}},
		{Status: ResolutionResolved},
		{Identity: Identity{AssemblyID: assembly}, Status: ResolutionInvalid},
		{Identity: Identity{AssemblyID: assembly}, Status: "unknown"},
		{Identity: Identity{AssemblyID: assembly}, FriendAssemblyIDs: []string{"foreign::assembly::Tests"}, Status: ResolutionResolved},
	} {
		if err := resolution.ValidateFor(request); !errors.Is(err, ErrIdentityInvalid) {
			t.Fatalf("resolution %+v error = %v", resolution, err)
		}
	}
}

func TestManifestProviderResolvesCSharpAssembly(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "service.csproj")
	if err := os.WriteFile(path, []byte(`<Project><PropertyGroup><AssemblyName>Acme.Service</AssemblyName></PropertyGroup></Project>`), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := NewManifestProvider()
	identity, err := provider.Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "service", ProjectRoot: root, Language: "csharp"})
	if err != nil {
		t.Fatal(err)
	}
	if identity.AssemblyID != "workspace::repo::service::assembly::Acme.Service" {
		t.Fatalf("identity = %+v", identity)
	}
}

func TestManifestProviderResolvesKotlinCompilation(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "build.gradle.kts")
	if err := os.WriteFile(path, []byte(`rootProject.name = "acme-app"`), 0o600); err != nil {
		t.Fatal(err)
	}
	identity, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ProjectRoot: root, Language: "kotlin"})
	if err != nil {
		t.Fatal(err)
	}
	if identity.CompilationModuleID != "workspace::repo::.::compilation::acme-app" {
		t.Fatalf("identity = %+v", identity)
	}
}

func TestManifestProviderRejectsAmbiguousAndInvalidManifests(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"one.csproj", "two.csproj"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(`<Project/>`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	resolution, err := NewManifestProvider().Resolve(Request{ProjectRoot: root, Language: "csharp"})
	if err != nil || resolution.Status != ResolutionAmbiguous {
		t.Fatalf("ambiguous resolution = %+v, error = %v", resolution, err)
	}
	invalid := t.TempDir()
	if err := os.WriteFile(filepath.Join(invalid, "service.csproj"), []byte(`<Project>`), 0o600); err != nil {
		t.Fatal(err)
	}
	resolution, err = NewManifestProvider().Resolve(Request{ProjectRoot: invalid, Language: "csharp"})
	if err != nil || resolution.Status != ResolutionInvalid {
		t.Fatalf("invalid resolution = %+v, error = %v", resolution, err)
	}
	frameworkRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(frameworkRoot, "service.csproj"), []byte(`<Project><PropertyGroup><TargetFrameworks>net8.0;net9.0</TargetFrameworks></PropertyGroup></Project>`), 0o600); err != nil {
		t.Fatal(err)
	}
	identity, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ProjectRoot: frameworkRoot, Language: "csharp"})
	if err != nil || identity.AssemblyID != "workspace::repo::.::assembly::service" {
		t.Fatalf("multi-target identity = %+v, error = %v", identity, err)
	}
}

func TestManifestProviderSelectsColocatedCSharpProjectByCompileItem(t *testing.T) {
	root := t.TempDir()
	projects := map[string]string{
		"service.csproj": `<Project><PropertyGroup><AssemblyName>Service</AssemblyName></PropertyGroup><ItemGroup><Compile Include="src/service/**/*.cs" /></ItemGroup></Project>`,
		"tests.csproj":   `<Project><PropertyGroup><AssemblyName>Tests</AssemblyName></PropertyGroup><ItemGroup><Compile Include="src/tests/**/*.cs" /></ItemGroup></Project>`,
	}
	for name, content := range projects {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	resolution, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ProjectRoot: root, Language: "csharp", FilePath: "src/tests/Feature.cs"})
	if err != nil || resolution.Status != ResolutionResolved || resolution.AssemblyID != "workspace::repo::.::assembly::Tests" {
		t.Fatalf("resolution = %+v, error = %v", resolution, err)
	}
}

func TestCSharpCompileOwnershipPatterns(t *testing.T) {
	for _, test := range []struct {
		name    string
		project string
		file    string
		want    bool
	}{
		{name: "windows glob", project: `<Project><ItemGroup><Compile Include="src\tests\**\*.cs" /></ItemGroup></Project>`, file: "src/tests/Feature.cs", want: true},
		{name: "exclude", project: `<Project><ItemGroup><Compile Include="src/**/*.cs" Exclude="src/generated/**" /></ItemGroup></Project>`, file: "src/generated/Feature.cs"},
		{name: "remove", project: `<Project><ItemGroup><Compile Include="src/**/*.cs" Remove="src/generated/**" /></ItemGroup></Project>`, file: "src/generated/Feature.cs"},
		{name: "conditional", project: `<Project><ItemGroup Condition="'$(Mode)' == 'Tests'"><Compile Include="src/tests/**/*.cs" /></ItemGroup></Project>`, file: "src/tests/Feature.cs"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := csharpExplicitlyIncludes([]byte(test.project), test.file)
			if err != nil || got != test.want {
				t.Fatalf("included = %v, error = %v", got, err)
			}
		})
	}
}

func TestManifestProviderResolvesCustomKotlinSourceSet(t *testing.T) {
	root := t.TempDir()
	content := `rootProject.name = "service"
val integrationTest by creating {
    kotlin.srcDir("integration")
}`
	if err := os.WriteFile(filepath.Join(root, "build.gradle.kts"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	resolution, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ProjectRoot: root, Language: "kotlin", FilePath: "integration/Feature.kt"})
	if err != nil || resolution.Status != ResolutionResolved || resolution.CompilationModuleID != "workspace::repo::.::compilation::service:integrationTest" {
		t.Fatalf("resolution = %+v, error = %v", resolution, err)
	}
}

func TestManifestProviderResolvesKotlinAssociateWithFriend(t *testing.T) {
	root := t.TempDir()
	content := `rootProject.name = "service"
test.associateWith(main)`
	if err := os.WriteFile(filepath.Join(root, "build.gradle.kts"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	resolution, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ProjectRoot: root, Language: "kotlin", FilePath: "src/main/kotlin/Service.kt"})
	want := "workspace::repo::.::compilation::service:test"
	if err != nil || len(resolution.FriendCompilationModuleIDs) != 1 || resolution.FriendCompilationModuleIDs[0] != want {
		t.Fatalf("resolution = %+v, error = %v", resolution, err)
	}
}

func TestManifestProviderIgnoresCommentedKotlinConfiguration(t *testing.T) {
	root := t.TempDir()
	content := `rootProject.name = "service"
// val fake by creating { kotlin.srcDir("generated") }
/* test.associateWith(main) */`
	if err := os.WriteFile(filepath.Join(root, "build.gradle.kts"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	resolution, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ProjectRoot: root, Language: "kotlin", FilePath: "generated/Feature.kt"})
	if err != nil || resolution.CompilationModuleID != "workspace::repo::.::compilation::service" || len(resolution.FriendCompilationModuleIDs) != 0 {
		t.Fatalf("resolution = %+v, error = %v", resolution, err)
	}
}

func TestManifestProviderReportsConflictingKotlinSourceSets(t *testing.T) {
	root := t.TempDir()
	content := `rootProject.name = "service"
val first by creating { kotlin.srcDir("generated") }
val second by creating { kotlin.srcDir("generated") }`
	if err := os.WriteFile(filepath.Join(root, "build.gradle.kts"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	resolution, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ProjectRoot: root, Language: "kotlin", FilePath: "generated/Feature.kt"})
	if err != nil || resolution.Status != ResolutionAmbiguous {
		t.Fatalf("resolution = %+v, error = %v", resolution, err)
	}
}

func TestManifestProviderReportsMissingFriendWithoutDroppingAssembly(t *testing.T) {
	root := t.TempDir()
	content := `<Project><PropertyGroup><AssemblyName>Service</AssemblyName></PropertyGroup><ItemGroup><InternalsVisibleTo Include="Missing.Tests" /></ItemGroup></Project>`
	if err := os.WriteFile(filepath.Join(root, "Service.csproj"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	resolution, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", RepositoryRoot: root, ProjectRoot: root, Language: "csharp", FilePath: "Service.cs"})
	if err != nil || resolution.AssemblyID == "" || len(resolution.Issues) != 1 || resolution.Issues[0].Status != ResolutionUnavailable {
		t.Fatalf("resolution = %+v, error = %v", resolution, err)
	}
}

func TestManifestProviderCachesRepositoryFriendModelUntilReset(t *testing.T) {
	root := t.TempDir()
	service := filepath.Join(root, "service")
	tests := filepath.Join(root, "tests")
	if err := os.MkdirAll(service, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tests, 0o755); err != nil {
		t.Fatal(err)
	}
	serviceXML := `<Project><PropertyGroup><AssemblyName>Service</AssemblyName></PropertyGroup><ItemGroup><InternalsVisibleTo Include="Tests" /></ItemGroup></Project>`
	if err := os.WriteFile(filepath.Join(service, "Service.csproj"), []byte(serviceXML), 0o600); err != nil {
		t.Fatal(err)
	}
	testProject := filepath.Join(tests, "Tests.csproj")
	if err := os.WriteFile(testProject, []byte(`<Project><PropertyGroup><AssemblyName>Tests</AssemblyName></PropertyGroup></Project>`), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := NewManifestProvider()
	request := Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "service", RepositoryRoot: root, ProjectRoot: service, Language: "csharp", FilePath: "service/First.cs"}
	first, err := provider.Resolve(request)
	if err != nil || len(first.FriendAssemblyIDs) != 1 {
		t.Fatalf("first = %+v, error = %v", first, err)
	}
	if err := os.Remove(testProject); err != nil {
		t.Fatal(err)
	}
	request.FilePath = "service/Second.cs"
	second, err := provider.Resolve(request)
	if err != nil || len(second.FriendAssemblyIDs) != 1 {
		t.Fatalf("cached = %+v, error = %v", second, err)
	}
	provider.Reset()
	third, err := provider.Resolve(request)
	if err != nil || len(third.FriendAssemblyIDs) != 0 || len(third.Issues) != 1 {
		t.Fatalf("reset = %+v, error = %v", third, err)
	}
}

func TestManifestProviderUsesAuthoritativeModelAndCachesResult(t *testing.T) {
	calls := 0
	model := ModelProviderFunc(func(request Request) (Resolution, bool, error) {
		calls++
		identity, err := BuildAssemblyID(request, "Model.Service")
		return Resolution{Identity: Identity{AssemblyID: identity}, Status: ResolutionResolved}, true, err
	})
	provider := NewManifestProviderWithModels(model)
	request := Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ProjectRoot: t.TempDir(), Language: "csharp", FilePath: "Service.cs"}
	for range 2 {
		resolution, err := provider.Resolve(request)
		if err != nil || resolution.AssemblyID != "workspace::repo::.::assembly::Model.Service" {
			t.Fatalf("resolution = %+v, error = %v", resolution, err)
		}
	}
	if calls != 1 {
		t.Fatalf("model calls = %d", calls)
	}
}

func TestManifestProviderIgnoresUnsupportedOrMissingProjects(t *testing.T) {
	provider := NewManifestProvider()
	identity, err := provider.Resolve(Request{ProjectRoot: t.TempDir(), Language: "go"})
	if err != nil || identity.Identity != (Identity{}) || identity.Status != "" {
		t.Fatalf("unsupported result = %+v, %v", identity, err)
	}
	identity, err = provider.Resolve(Request{ProjectRoot: t.TempDir(), Language: "kotlin"})
	if err != nil || identity.Status != ResolutionUnavailable || identity.Identity != (Identity{}) {
		t.Fatalf("missing result = %+v, %v", identity, err)
	}
}

func TestManifestProviderResolvesInternalsVisibleToAssembly(t *testing.T) {
	root := t.TempDir()
	service := filepath.Join(root, "service")
	tests := filepath.Join(root, "tests")
	for _, dir := range []string{service, tests} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	serviceProject := `<Project><PropertyGroup><AssemblyName>Service</AssemblyName></PropertyGroup><ItemGroup><InternalsVisibleTo Include="Tests" /></ItemGroup></Project>`
	testsProject := `<Project><PropertyGroup><AssemblyName>Tests</AssemblyName></PropertyGroup></Project>`
	if err := os.WriteFile(filepath.Join(service, "service.csproj"), []byte(serviceProject), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tests, "tests.csproj"), []byte(testsProject), 0o600); err != nil {
		t.Fatal(err)
	}
	resolution, err := NewManifestProvider().Resolve(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "service", RepositoryRoot: root, ProjectRoot: service, Language: "csharp", FilePath: "service/Service.cs"})
	if err != nil || len(resolution.FriendAssemblyIDs) != 1 || resolution.FriendAssemblyIDs[0] != "workspace::repo::tests::assembly::Tests" {
		t.Fatalf("resolution = %+v, error = %v", resolution, err)
	}
}

func TestManifestProviderResetRefreshesManifestSnapshot(t *testing.T) {
	root := t.TempDir()
	projectPath := filepath.Join(root, "service.csproj")
	writeProject := func(name string) {
		t.Helper()
		content := []byte(`<Project><PropertyGroup><AssemblyName>` + name + `</AssemblyName></PropertyGroup></Project>`)
		if err := os.WriteFile(projectPath, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	request := Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "service", ProjectRoot: root, Language: "csharp"}
	provider := NewManifestProvider()
	writeProject("First")
	first, err := provider.Resolve(request)
	if err != nil {
		t.Fatal(err)
	}
	writeProject("Second")
	cached, err := provider.Resolve(request)
	if err != nil {
		t.Fatal(err)
	}
	provider.Reset()
	refreshed, err := provider.Resolve(request)
	if err != nil {
		t.Fatal(err)
	}
	if first.AssemblyID != cached.AssemblyID || refreshed.AssemblyID != "workspace::repo::service::assembly::Second" {
		t.Fatalf("identities = first=%q cached=%q refreshed=%q", first.AssemblyID, cached.AssemblyID, refreshed.AssemblyID)
	}
}

func TestManifestProviderConcurrentResolve(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "service.csproj"), []byte(`<Project><PropertyGroup><AssemblyName>Acme.Service</AssemblyName></PropertyGroup></Project>`), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := NewManifestProvider()
	request := Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "service", ProjectRoot: root, Language: "csharp"}
	var wait sync.WaitGroup
	errorsFound := make(chan error, 16)
	for range 16 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			identity, err := provider.Resolve(request)
			if err != nil {
				errorsFound <- err
				return
			}
			if identity.AssemblyID != "workspace::repo::service::assembly::Acme.Service" {
				errorsFound <- errors.New("unexpected concurrent identity")
			}
		}()
	}
	wait.Wait()
	close(errorsFound)
	for err := range errorsFound {
		t.Error(err)
	}
}
