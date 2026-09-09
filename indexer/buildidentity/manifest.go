package buildidentity

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// ErrManifestUnavailable identifies a project without a supported build manifest.
var ErrManifestUnavailable = errors.New("build manifest unavailable")

// ErrManifestAmbiguous identifies multiple build manifests without a deterministic choice.
var ErrManifestAmbiguous = errors.New("build manifest is ambiguous")

// ErrManifestInvalid identifies malformed build metadata.
var ErrManifestInvalid = errors.New("build manifest is invalid")

// ManifestProvider resolves C# assembly and Kotlin compilation identities from project manifests.
type ManifestProvider struct {
	mu    sync.Mutex
	cache map[string]Identity
}

// NewManifestProvider creates a cached manifest-backed build identity provider.
func NewManifestProvider() *ManifestProvider {
	return &ManifestProvider{cache: make(map[string]Identity)}
}

// Resolve reads the supported manifest for the requested language and project.
func (provider *ManifestProvider) Resolve(request Request) (Identity, error) {
	if provider == nil || request.ProjectRoot == "" {
		return Identity{}, nil
	}
	key := strings.ToLower(request.Language) + "\x00" + filepath.Clean(request.ProjectRoot)
	provider.mu.Lock()
	if identity, ok := provider.cache[key]; ok {
		provider.mu.Unlock()
		return identity, nil
	}
	provider.mu.Unlock()
	identity, err := resolveManifestIdentity(request)
	if err != nil {
		return Identity{}, err
	}
	provider.mu.Lock()
	provider.cache[key] = identity
	provider.mu.Unlock()
	return identity, nil
}

func resolveManifestIdentity(request Request) (Identity, error) {
	switch strings.ToLower(request.Language) {
	case "csharp":
		return resolveCSharpAssembly(request)
	case "kotlin":
		return resolveKotlinCompilation(request)
	default:
		return Identity{}, nil
	}
}

func resolveCSharpAssembly(request Request) (Identity, error) {
	paths, err := filepath.Glob(filepath.Join(request.ProjectRoot, "*.csproj"))
	if err != nil {
		return Identity{}, fmt.Errorf("%w: scan csharp projects: %v", ErrManifestInvalid, err)
	}
	if len(paths) == 0 {
		return Identity{}, nil
	}
	if len(paths) > 1 {
		return Identity{}, fmt.Errorf("%w: project=%q", ErrManifestAmbiguous, request.ProjectRoot)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		return Identity{}, fmt.Errorf("%w: read %q: %v", ErrManifestInvalid, paths[0], err)
	}
	name, err := parseAssemblyName(data)
	if err != nil {
		return Identity{}, err
	}
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(paths[0]), filepath.Ext(paths[0]))
	}
	return Identity{AssemblyID: canonicalBuildID(request, "assembly", name)}, nil
}

func resolveKotlinCompilation(request Request) (Identity, error) {
	paths := make([]string, 0, 3)
	for _, name := range []string{"build.gradle.kts", "build.gradle", "pom.xml"} {
		candidate := filepath.Join(request.ProjectRoot, name)
		if _, err := os.Stat(candidate); err == nil {
			paths = append(paths, candidate)
		}
	}
	if len(paths) == 0 {
		return Identity{}, nil
	}
	if len(paths) > 1 {
		return Identity{}, fmt.Errorf("%w: project=%q", ErrManifestAmbiguous, request.ProjectRoot)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		return Identity{}, fmt.Errorf("%w: read %q: %v", ErrManifestInvalid, paths[0], err)
	}
	name, err := parseKotlinModuleName(filepath.Base(paths[0]), data)
	if err != nil {
		return Identity{}, err
	}
	if name == "" {
		name = filepath.Base(filepath.Clean(request.ProjectRoot))
	}
	return Identity{CompilationModuleID: canonicalBuildID(request, "compilation", name)}, nil
}

func parseAssemblyName(data []byte) (string, error) {
	var project struct {
		Properties []struct {
			AssemblyName     string `xml:"AssemblyName"`
			TargetFramework  string `xml:"TargetFramework"`
			TargetFrameworks string `xml:"TargetFrameworks"`
		} `xml:"PropertyGroup"`
	}
	if err := xml.Unmarshal(data, &project); err != nil {
		return "", fmt.Errorf("%w: csharp project XML: %v", ErrManifestInvalid, err)
	}
	for _, group := range project.Properties {
		frameworks := strings.TrimSpace(group.TargetFrameworks)
		if frameworks != "" && strings.Contains(frameworks, ";") {
			return "", fmt.Errorf("%w: multiple target frameworks", ErrManifestAmbiguous)
		}
		if name := strings.TrimSpace(group.AssemblyName); name != "" {
			return name, nil
		}
	}
	return "", nil
}

func parseKotlinModuleName(fileName string, data []byte) (string, error) {
	if fileName == "pom.xml" {
		var pom struct {
			ArtifactID string `xml:"artifactId"`
		}
		if err := xml.Unmarshal(data, &pom); err != nil {
			return "", fmt.Errorf("%w: kotlin pom XML: %v", ErrManifestInvalid, err)
		}
		return strings.TrimSpace(pom.ArtifactID), nil
	}
	pattern := regexp.MustCompile(`(?m)^\s*(?:rootProject\.name|project\.name)\s*=\s*["']([^"']+)["']`)
	match := pattern.FindSubmatch(data)
	if len(match) == 2 {
		return strings.TrimSpace(string(match[1])), nil
	}
	return "", nil
}

func canonicalBuildID(request Request, kind, name string) string {
	parts := []string{request.WorkspaceID, request.RepoPrefix, request.ProjectID, kind, name}
	for index := range parts {
		parts[index] = strings.TrimSpace(strings.ReplaceAll(parts[index], "::", ":"))
	}
	return strings.Join(parts, "::")
}
