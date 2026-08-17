// Package moduleindex provides project-scoped build module context for indexing.
package moduleindex

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/projectindex"
)

// Module describes build metadata owned by one physical project.
type Module struct {
	ProjectID    string
	Root         string
	Language     string
	Name         string
	Dependencies []manifest.Spec
	Aliases      map[string]string
}

// Index stores project-scoped module metadata and resolves it by source path.
type Index struct {
	projects map[string]Module
	ordered  []string
}

// New creates an empty project module index.
func New() *Index {
	return &Index{projects: map[string]Module{}}
}

// Scan builds module metadata for every project discovered by projects.
func Scan(projects *projectindex.Index) (*Index, error) {
	index := New()
	if projects == nil {
		return index, nil
	}
	for _, project := range projects.Projects() {
		module, err := scanProject(project)
		if err != nil {
			return nil, err
		}
		index.projects[project.RelRoot] = module
		index.ordered = append(index.ordered, project.RelRoot)
	}
	sort.Slice(index.ordered, func(i, j int) bool {
		if len(index.ordered[i]) == len(index.ordered[j]) {
			return index.ordered[i] < index.ordered[j]
		}
		return len(index.ordered[i]) > len(index.ordered[j])
	})
	return index, nil
}

// LookupRelPath returns the module owning a repository-relative source path.
func (index *Index) LookupRelPath(relPath string) (Module, bool) {
	if index == nil {
		return Module{}, false
	}
	relPath = normalizeRel(relPath)
	for _, relRoot := range index.ordered {
		if relRoot == "." || relPath == relRoot || strings.HasPrefix(relPath, relRoot+"/") {
			module, ok := index.projects[relRoot]
			return module, ok
		}
	}
	return Module{}, false
}

func scanProject(project projectindex.Project) (Module, error) {
	name, language, err := detectModule(project.Root)
	if err != nil {
		return Module{}, err
	}
	dependencies := manifest.ScanProject(project.Root)
	aliases := make(map[string]string)
	for _, dependency := range dependencies {
		if dependency.Alias != "" {
			aliases[dependency.Path] = dependency.Alias
		}
	}
	return Module{
		ProjectID:    project.ID,
		Root:         project.Root,
		Language:     language,
		Name:         name,
		Dependencies: dependencies,
		Aliases:      aliases,
	}, nil
}

func detectModule(root string) (string, string, error) {
	checks := []struct {
		file     string
		language string
		read     func([]byte) string
	}{
		{"go.mod", "go", parseLineValue("module ")},
		{"package.json", "javascript", parseJSONName},
		{"Cargo.toml", "rust", parseTOMLValue("name")},
		{"pyproject.toml", "python", parsePythonProjectName},
		{"pom.xml", "java", parseXMLValue("artifactId")},
		{"composer.json", "php", parseJSONName},
		{"build.gradle", "java", parseGradleName},
		{"build.gradle.kts", "kotlin", parseGradleName},
		{"Gemfile", "ruby", manifest.ParseGemfileName},
		{"mix.exs", "elixir", manifest.ParseMixProjectName},
	}
	for _, check := range checks {
		data, err := os.ReadFile(filepath.Join(root, check.file))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", "", fmt.Errorf("read module manifest %s: %w", check.file, err)
		}
		if name := strings.TrimSpace(check.read(data)); name != "" {
			return name, check.language, nil
		}
	}
	return "", "", nil
}

func parseLineValue(prefix string) func([]byte) string {
	return func(data []byte) string {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, prefix) {
				return strings.TrimSpace(strings.TrimPrefix(line, prefix))
			}
		}
		return ""
	}
}

func parseJSONName(data []byte) string {
	var value struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(data, &value) != nil {
		return ""
	}
	return value.Name
}

func parseTOMLValue(key string) func([]byte) string {
	return func(data []byte) string {
		pattern := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(key) + `\s*=\s*["']([^"']+)["']`)
		match := pattern.FindSubmatch(data)
		if len(match) == 2 {
			return string(match[1])
		}
		return ""
	}
}

func parsePythonProjectName(data []byte) string {
	if name := parseTOMLSectionValue(string(data), "project", "name"); name != "" {
		return name
	}
	return parseTOMLSectionValue(string(data), "tool.poetry", "name")
}

func parseTOMLSectionValue(data, section, key string) string {
	current := ""
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			current = strings.Trim(line, "[]")
			continue
		}
		if current == section {
			if value := parseTOMLValue(key)([]byte(line)); value != "" {
				return value
			}
		}
	}
	return ""
}

func parseXMLValue(element string) func([]byte) string {
	return func(data []byte) string {
		pattern := regexp.MustCompile(`(?s)<` + regexp.QuoteMeta(element) + `>\s*([^<]+)\s*</` + regexp.QuoteMeta(element) + `>`)
		match := pattern.FindSubmatch(data)
		if len(match) == 2 {
			return strings.TrimSpace(string(match[1]))
		}
		return ""
	}
}

func parseGradleName(data []byte) string {
	pattern := regexp.MustCompile(`(?m)^\s*(?:rootProject\.name|project\.name)\s*=\s*["']([^"']+)["']`)
	match := pattern.FindSubmatch(data)
	if len(match) == 2 {
		return string(match[1])
	}
	return ""
}

func normalizeRel(path string) string {
	path = filepath.ToSlash(path)
	path = strings.TrimPrefix(path, "./")
	if path == "" {
		return "."
	}
	return path
}
