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
	cache map[string]manifestResolution
}

type manifestResolution struct {
	resolution Resolution
}

// NewManifestProvider creates a cached manifest-backed build identity provider.
func NewManifestProvider() *ManifestProvider {
	return &ManifestProvider{cache: make(map[string]manifestResolution)}
}

// Reset discards identities cached for a previous Phase 0 project snapshot.
func (provider *ManifestProvider) Reset() {
	if provider == nil {
		return
	}
	provider.mu.Lock()
	provider.cache = make(map[string]manifestResolution)
	provider.mu.Unlock()
}

// Resolve reads the supported manifest for the requested language and project.
func (provider *ManifestProvider) Resolve(request Request) (Resolution, error) {
	if provider == nil || request.ProjectRoot == "" {
		return Resolution{}, nil
	}
	key := manifestCacheKey(request)
	provider.mu.Lock()
	if resolution, ok := provider.cache[key]; ok {
		provider.mu.Unlock()
		return resolution.resolution, nil
	}
	provider.mu.Unlock()
	identity, err := resolveManifestIdentity(request)
	resolution := manifestOutcome(identity, err)
	if resolution.Status == ResolutionResolved {
		friends, friendErr := resolveCSharpFriends(request)
		if friendErr != nil {
			resolution = manifestOutcome(Identity{}, friendErr)
		} else {
			resolution.FriendAssemblyIDs = friends
		}
		compilationFriends, compilationErr := resolveKotlinFriends(request, resolution.CompilationModuleID)
		if compilationErr != nil {
			resolution = manifestOutcome(Identity{}, compilationErr)
		} else {
			resolution.FriendCompilationModuleIDs = compilationFriends
		}
	}
	provider.mu.Lock()
	provider.cache[key] = manifestResolution{resolution: resolution}
	provider.mu.Unlock()
	return resolution, nil
}

// manifestOutcome converts expected manifest failures into conservative results.
func manifestOutcome(identity Identity, err error) Resolution {
	if err == nil {
		if identity == (Identity{}) {
			return Resolution{}
		}
		return Resolution{Identity: identity, Status: ResolutionResolved}
	}
	status := ResolutionInvalid
	switch {
	case errors.Is(err, ErrManifestUnavailable):
		status = ResolutionUnavailable
	case errors.Is(err, ErrManifestAmbiguous):
		status = ResolutionAmbiguous
	}
	return Resolution{Status: status, Message: err.Error()}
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
		return Identity{}, fmt.Errorf("%w: project=%q language=csharp", ErrManifestUnavailable, request.ProjectRoot)
	}
	if len(paths) > 1 {
		paths, err = selectCSharpProject(paths, request)
		if err != nil {
			return Identity{}, err
		}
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
	identity, err := BuildAssemblyID(request, name)
	if err != nil {
		return Identity{}, err
	}
	return Identity{AssemblyID: identity}, nil
}

// selectCSharpProject uses explicit compile items to disambiguate colocated projects.
func selectCSharpProject(paths []string, request Request) ([]string, error) {
	relFile := projectRelativeFile(request)
	matches := make([]string, 0, 1)
	for _, path := range paths {
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("%w: read %q: %v", ErrManifestInvalid, path, readErr)
		}
		included, parseErr := csharpExplicitlyIncludes(data, relFile)
		if parseErr != nil {
			return nil, parseErr
		}
		if included {
			matches = append(matches, path)
		}
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("%w: project=%q source=%q", ErrManifestAmbiguous, request.ProjectRoot, request.FilePath)
	}
	return matches, nil
}

func csharpExplicitlyIncludes(data []byte, relFile string) (bool, error) {
	var project struct {
		Items []struct {
			Compile []struct {
				Include string `xml:"Include,attr"`
			} `xml:"Compile"`
		} `xml:"ItemGroup"`
	}
	if err := xml.Unmarshal(data, &project); err != nil {
		return false, fmt.Errorf("%w: csharp project XML: %v", ErrManifestInvalid, err)
	}
	for _, group := range project.Items {
		for _, item := range group.Compile {
			if csharpCompilePatternMatches(item.Include, relFile) {
				return true, nil
			}
		}
	}
	return false, nil
}

func csharpCompilePatternMatches(pattern, relFile string) bool {
	pattern = filepath.ToSlash(strings.TrimSpace(pattern))
	if pattern == "" {
		return false
	}
	if pattern == relFile {
		return true
	}
	if strings.HasSuffix(pattern, "/**/*.cs") {
		return strings.HasPrefix(relFile, strings.TrimSuffix(pattern, "**/*.cs")) && strings.HasSuffix(relFile, ".cs")
	}
	if strings.HasSuffix(pattern, "/*.cs") {
		prefix := strings.TrimSuffix(pattern, "*.cs")
		return strings.HasPrefix(relFile, prefix) && !strings.Contains(strings.TrimPrefix(relFile, prefix), "/") && strings.HasSuffix(relFile, ".cs")
	}
	return false
}

func projectRelativeFile(request Request) string {
	filePath := strings.Trim(filepath.ToSlash(filepath.Clean(request.FilePath)), "/")
	projectID := strings.Trim(filepath.ToSlash(request.ProjectID), "/")
	if projectID != "" && projectID != "." {
		filePath = strings.TrimPrefix(filePath, projectID+"/")
	}
	return filePath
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
		return Identity{}, fmt.Errorf("%w: project=%q language=kotlin", ErrManifestUnavailable, request.ProjectRoot)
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
	if sourceSet := kotlinSourceSetFromManifest(request, data); sourceSet != "" {
		name += ":" + sourceSet
	}
	identity, err := BuildCompilationModuleID(request, name)
	if err != nil {
		return Identity{}, err
	}
	return Identity{CompilationModuleID: identity}, nil
}

func kotlinSourceSetFromManifest(request Request, data []byte) string {
	if sourceSet := kotlinSourceSet(request); sourceSet != "" {
		return sourceSet
	}
	filePath := projectRelativeFile(request)
	pattern := regexp.MustCompile(`(?s)(?:create\s*\(\s*["']([^"']+)["']\s*\)|(?:val\s+)?([A-Za-z][A-Za-z0-9_]*)\s+by\s+creating).*?kotlin\.srcDir\s*\(\s*["']([^"']+)["']\s*\)`)
	for _, match := range pattern.FindAllSubmatch(data, -1) {
		if len(match) != 4 {
			continue
		}
		dir := strings.Trim(filepath.ToSlash(string(match[3])), "/")
		if filePath == dir || strings.HasPrefix(filePath, dir+"/") {
			name := strings.TrimSpace(string(match[1]))
			if name == "" {
				name = strings.TrimSpace(string(match[2]))
			}
			return name
		}
	}
	return ""
}

// manifestCacheKey isolates file-sensitive project and source-set ownership.
func manifestCacheKey(request Request) string {
	return strings.Join([]string{request.WorkspaceID, request.RepoPrefix, request.ProjectID, strings.ToLower(request.Language), filepath.Clean(request.ProjectRoot), projectRelativeFile(request)}, "\x00")
}

// kotlinSourceSet extracts the conventional Gradle source-set segment from a source path.
func kotlinSourceSet(request Request) string {
	if !strings.EqualFold(request.Language, "kotlin") {
		return ""
	}
	filePath := projectRelativeFile(request)
	parts := strings.Split(strings.Trim(filePath, "/"), "/")
	for index := 0; index+1 < len(parts); index++ {
		if parts[index] == "src" {
			return strings.TrimSpace(parts[index+1])
		}
	}
	return ""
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
