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
	mu          sync.Mutex
	cache       map[string]manifestResolution
	friendCache map[string]friendResolution
	fileCache   map[string]fileResolution
	models      []ModelProvider
}

type manifestResolution struct {
	resolution Resolution
}

type friendResolution struct {
	identities []string
	err        error
}

type fileResolution struct {
	data []byte
	err  error
}

// NewManifestProvider creates a cached manifest-backed build identity provider.
func NewManifestProvider() *ManifestProvider {
	return &ManifestProvider{cache: make(map[string]manifestResolution), friendCache: make(map[string]friendResolution), fileCache: make(map[string]fileResolution)}
}

// NewManifestProviderWithModels creates a provider with authoritative build-model adapters.
func NewManifestProviderWithModels(models ...ModelProvider) *ManifestProvider {
	provider := NewManifestProvider()
	provider.models = append([]ModelProvider(nil), models...)
	return provider
}

// Reset discards identities cached for a previous Phase 0 project snapshot.
func (provider *ManifestProvider) Reset() {
	if provider == nil {
		return
	}
	provider.mu.Lock()
	provider.cache = make(map[string]manifestResolution)
	provider.friendCache = make(map[string]friendResolution)
	provider.fileCache = make(map[string]fileResolution)
	provider.mu.Unlock()
}

// Resolve reads the supported manifest for the requested language and project.
func (provider *ManifestProvider) Resolve(request Request) (Resolution, error) {
	if provider == nil || request.ProjectRoot == "" {
		return Resolution{}, nil
	}
	key := manifestCacheKey(request)
	provider.mu.Lock()
	defer provider.mu.Unlock()
	if resolution, ok := provider.cache[key]; ok {
		return resolution.resolution, nil
	}
	modelIssues := make([]Issue, 0, len(provider.models))
	for _, model := range provider.models {
		if model == nil {
			continue
		}
		resolution, handled, err := model.ResolveModel(request)
		if err != nil {
			modelIssues = append(modelIssues, Issue{Status: ResolutionUnavailable, Message: err.Error()})
			continue
		}
		if handled {
			resolution.Issues = append(resolution.Issues, modelIssues...)
			resolution = resolution.Normalize()
			provider.cache[key] = manifestResolution{resolution: resolution}
			return resolution, nil
		}
	}
	identity, err := provider.resolveManifestIdentity(request)
	resolution := manifestOutcome(identity, err)
	resolution.Issues = append(resolution.Issues, modelIssues...)
	if resolution.Status == ResolutionResolved {
		friends, friendErr := provider.resolveCSharpFriendsCached(request, resolution.AssemblyID)
		if friendErr != nil {
			resolution.Issues = append(resolution.Issues, issueFromError(friendErr))
		} else {
			resolution.FriendAssemblyIDs = friends
		}
		compilationFriends, compilationErr := provider.resolveKotlinFriendsCached(request, resolution.CompilationModuleID)
		if compilationErr != nil {
			resolution.Issues = append(resolution.Issues, issueFromError(compilationErr))
		} else {
			resolution.FriendCompilationModuleIDs = compilationFriends
		}
	}
	provider.cache[key] = manifestResolution{resolution: resolution}
	return resolution, nil
}

func (provider *ManifestProvider) resolveCSharpFriendsCached(request Request, assemblyID string) ([]string, error) {
	if assemblyID == "" {
		return nil, nil
	}
	key := "csharp\x00" + assemblyID
	if cached, ok := provider.friendCache[key]; ok {
		return append([]string(nil), cached.identities...), cached.err
	}
	identities, err := resolveCSharpFriends(request, provider.readManifest)
	provider.friendCache[key] = friendResolution{identities: append([]string(nil), identities...), err: err}
	return identities, err
}

func (provider *ManifestProvider) resolveKotlinFriendsCached(request Request, compilationID string) ([]string, error) {
	if compilationID == "" {
		return nil, nil
	}
	key := "kotlin\x00" + compilationID
	if cached, ok := provider.friendCache[key]; ok {
		return append([]string(nil), cached.identities...), cached.err
	}
	identities, err := resolveKotlinFriends(request, compilationID, provider.readManifest)
	provider.friendCache[key] = friendResolution{identities: append([]string(nil), identities...), err: err}
	return identities, err
}

func (provider *ManifestProvider) readManifest(path string) ([]byte, error) {
	path = filepath.Clean(path)
	if cached, ok := provider.fileCache[path]; ok {
		return append([]byte(nil), cached.data...), cached.err
	}
	data, err := os.ReadFile(path)
	provider.fileCache[path] = fileResolution{data: append([]byte(nil), data...), err: err}
	return data, err
}

func issueFromError(err error) Issue {
	outcome := manifestOutcome(Identity{}, err)
	return Issue{Status: outcome.Status, Message: outcome.Message}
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

func (provider *ManifestProvider) resolveManifestIdentity(request Request) (Identity, error) {
	switch strings.ToLower(request.Language) {
	case "csharp":
		return provider.resolveCSharpAssembly(request)
	case "kotlin":
		return provider.resolveKotlinCompilation(request)
	default:
		return Identity{}, nil
	}
}

func (provider *ManifestProvider) resolveCSharpAssembly(request Request) (Identity, error) {
	paths, err := filepath.Glob(filepath.Join(request.ProjectRoot, "*.csproj"))
	if err != nil {
		return Identity{}, fmt.Errorf("%w: scan csharp projects: %v", ErrManifestInvalid, err)
	}
	if len(paths) == 0 {
		return Identity{}, fmt.Errorf("%w: project=%q language=csharp", ErrManifestUnavailable, request.ProjectRoot)
	}
	if len(paths) > 1 {
		paths, err = selectCSharpProject(paths, request, provider.readManifest)
		if err != nil {
			return Identity{}, err
		}
	}
	data, err := provider.readManifest(paths[0])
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

func projectRelativeFile(request Request) string {
	filePath := strings.Trim(filepath.ToSlash(filepath.Clean(request.FilePath)), "/")
	projectID := strings.Trim(filepath.ToSlash(request.ProjectID), "/")
	if projectID != "" && projectID != "." {
		filePath = strings.TrimPrefix(filePath, projectID+"/")
	}
	return filePath
}

func (provider *ManifestProvider) resolveKotlinCompilation(request Request) (Identity, error) {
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
	data, err := provider.readManifest(paths[0])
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
	sourceSet, err := kotlinSourceSetFromManifest(request, data)
	if err != nil {
		return Identity{}, err
	}
	if sourceSet != "" {
		name += ":" + sourceSet
	}
	identity, err := BuildCompilationModuleID(request, name)
	if err != nil {
		return Identity{}, err
	}
	return Identity{CompilationModuleID: identity}, nil
}

func kotlinSourceSetFromManifest(request Request, data []byte) (string, error) {
	if sourceSet := kotlinSourceSet(request); sourceSet != "" {
		return sourceSet, nil
	}
	filePath := projectRelativeFile(request)
	data = stripGradleComments(data)
	pattern := regexp.MustCompile(`(?s)(?:create\s*\(\s*["']([^"']+)["']\s*\)|(?:val\s+)?([A-Za-z][A-Za-z0-9_]*)\s+by\s+creating).*?kotlin\.srcDir\s*\(\s*["']([^"']+)["']\s*\)`)
	matches := make(map[string]struct{})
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
			matches[name] = struct{}{}
		}
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("%w: source=%q matches multiple Kotlin source sets", ErrManifestAmbiguous, request.FilePath)
	}
	for name := range matches {
		return name, nil
	}
	return "", nil
}

func stripGradleComments(data []byte) []byte {
	result := make([]byte, 0, len(data))
	inBlock := false
	for index := 0; index < len(data); index++ {
		if inBlock {
			if index+1 < len(data) && data[index] == '*' && data[index+1] == '/' {
				inBlock = false
				index++
			}
			continue
		}
		if index+1 < len(data) && data[index] == '/' && data[index+1] == '*' {
			inBlock = true
			index++
			continue
		}
		if index+1 < len(data) && data[index] == '/' && data[index+1] == '/' {
			for index < len(data) && data[index] != '\n' {
				index++
			}
			result = append(result, '\n')
			continue
		}
		result = append(result, data[index])
	}
	return result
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
