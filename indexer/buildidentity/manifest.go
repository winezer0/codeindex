package buildidentity

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrManifestUnavailable identifies a project without a supported build manifest.
var ErrManifestUnavailable = errors.New("build manifest unavailable")

// ErrManifestAmbiguous identifies multiple build manifests without a deterministic choice.
var ErrManifestAmbiguous = errors.New("build manifest is ambiguous")

// ErrManifestInvalid identifies malformed build metadata.
var ErrManifestInvalid = errors.New("build manifest is invalid")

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

func (provider *ManifestProvider) resolveManifestIdentity(request Request, generation uint64) (Identity, error) {
	switch strings.ToLower(request.Language) {
	case "csharp":
		return provider.resolveCSharpAssembly(request, generation)
	case "kotlin":
		return provider.resolveKotlinCompilation(request, generation)
	default:
		return Identity{}, nil
	}
}

func (provider *ManifestProvider) resolveCSharpAssembly(request Request, generation uint64) (Identity, error) {
	paths, err := filepath.Glob(filepath.Join(request.ProjectRoot, "*.csproj"))
	if err != nil {
		return Identity{}, fmt.Errorf("%w: scan csharp projects: %v", ErrManifestInvalid, err)
	}
	if len(paths) == 0 {
		return Identity{}, fmt.Errorf("%w: project=%q language=csharp", ErrManifestUnavailable, request.ProjectRoot)
	}
	if len(paths) > 1 {
		paths, err = selectCSharpProject(paths, request, func(path string) ([]byte, error) { return provider.readManifestAt(generation, path) })
		if err != nil {
			return Identity{}, err
		}
	}
	data, err := provider.readManifestAt(generation, paths[0])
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

func (provider *ManifestProvider) resolveKotlinCompilation(request Request, generation uint64) (Identity, error) {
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
	data, err := provider.readManifestAt(generation, paths[0])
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
