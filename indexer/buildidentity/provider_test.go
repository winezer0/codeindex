package buildidentity

import (
	"errors"
	"os"
	"path/filepath"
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
	identity = identity.Normalize()
	if identity.AssemblyID != "assembly" || identity.CompilationModuleID != "compilation" {
		t.Fatalf("identity = %+v", identity)
	}
	if _, err := ProviderFunc(func(Request) (Identity, error) { return Identity{}, expected }).Resolve(Request{}); !errors.Is(err, expected) {
		t.Fatalf("error = %v", err)
	}
	identity, err = ProviderFunc(nil).Resolve(Request{})
	if err != nil || identity != (Identity{}) {
		t.Fatalf("nil provider result = %+v, %v", identity, err)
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
	_, err := NewManifestProvider().Resolve(Request{ProjectRoot: root, Language: "csharp"})
	if !errors.Is(err, ErrManifestAmbiguous) {
		t.Fatalf("ambiguous error = %v", err)
	}
	invalid := t.TempDir()
	if err := os.WriteFile(filepath.Join(invalid, "service.csproj"), []byte(`<Project>`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = NewManifestProvider().Resolve(Request{ProjectRoot: invalid, Language: "csharp"})
	if !errors.Is(err, ErrManifestInvalid) {
		t.Fatalf("invalid error = %v", err)
	}
	frameworkRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(frameworkRoot, "service.csproj"), []byte(`<Project><PropertyGroup><TargetFrameworks>net8.0;net9.0</TargetFrameworks></PropertyGroup></Project>`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = NewManifestProvider().Resolve(Request{ProjectRoot: frameworkRoot, Language: "csharp"})
	if !errors.Is(err, ErrManifestAmbiguous) {
		t.Fatalf("multi-target error = %v", err)
	}
}

func TestManifestProviderIgnoresUnsupportedOrMissingProjects(t *testing.T) {
	provider := NewManifestProvider()
	identity, err := provider.Resolve(Request{ProjectRoot: t.TempDir(), Language: "go"})
	if err != nil || identity != (Identity{}) {
		t.Fatalf("unsupported result = %+v, %v", identity, err)
	}
	identity, err = provider.Resolve(Request{ProjectRoot: t.TempDir(), Language: "kotlin"})
	if err != nil || identity != (Identity{}) {
		t.Fatalf("missing result = %+v, %v", identity, err)
	}
}
