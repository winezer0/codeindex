// Package moduleindex provides project-scoped build module context for indexing.
package moduleindex

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/projectindex"
	"github.com/winezer0/parser/basetypes"
	"golang.org/x/mod/modfile"
)

// Module describes build metadata owned by one physical project.
type Module struct {
	ProjectID            string
	Ecosystem            string
	RelRoot              string
	Root                 string
	ManifestPath         string
	Name                 string
	Dependencies         []manifest.Spec
	Aliases              map[string]string
	Runtime              basetypes.RuntimeEnvironment
	RustCrateTargets     []basetypes.RustCrateTarget
	RustLibraryCrateName string
	RustLibraryTargetID  string
	rustTargetIndex      *rustCrateTargetIndex
}

// Index stores project-scoped module metadata and resolves it by source path.
type Index struct {
	projects map[string]map[string]Module
	ordered  []string
}

// New creates an empty project module index.
func New() *Index {
	return &Index{projects: map[string]map[string]Module{}}
}

// Scan builds module metadata for every project discovered by projects.
func Scan(projects *projectindex.Index) (*Index, error) {
	index := New()
	if projects == nil {
		return index, nil
	}
	for _, project := range projects.Projects() {
		modules, err := scanProject(project)
		if err != nil {
			return nil, err
		}
		index.projects[project.RelRoot] = modules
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

// ScanContext builds module metadata while honoring cancellation between
// projects and manifest processing.
func ScanContext(ctx context.Context, projects *projectindex.Index) (*Index, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	index := New()
	if projects == nil {
		return index, nil
	}
	for _, project := range projects.Projects() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		modules, err := scanProject(project)
		if err != nil {
			return nil, err
		}
		index.projects[project.RelRoot] = modules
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

// LookupRelPath returns the language ecosystem module owning a repository-relative source path.
func (index *Index) LookupRelPath(relPath, language string) (Module, bool) {
	if index == nil {
		return Module{}, false
	}
	relPath = normalizeRel(relPath)
	for _, relRoot := range index.ordered {
		if relRoot == "." || relPath == relRoot || strings.HasPrefix(relPath, relRoot+"/") {
			module, ok := index.projects[relRoot][ecosystemForLanguage(language)]
			return module, ok
		}
	}
	return Module{}, false
}

// ModulesForProject returns every ecosystem module for one project in stable ecosystem order.
func (index *Index) ModulesForProject(projectID string) []Module {
	if index == nil {
		return nil
	}
	modules := index.projects[normalizeRel(projectID)]
	result := make([]Module, 0, len(modules))
	for _, module := range modules {
		result = append(result, module)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Ecosystem < result[j].Ecosystem })
	return result
}
func scanProject(project projectindex.Project) (map[string]Module, error) {
	modules := make(map[string]Module)
	entries, err := os.ReadDir(project.Root)
	if err != nil {
		return nil, fmt.Errorf("read project directory: %w", err)
	}
	for _, entry := range entries {
		candidate, ok := moduleCandidates[entry.Name()]
		if !ok || entry.IsDir() {
			continue
		}
		if _, exists := modules[candidate.ecosystem]; exists {
			continue
		}
		path := filepath.Join(project.Root, candidate.file)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read module manifest %s: %w", candidate.file, err)
		}
		if err := candidate.validate(data); err != nil {
			return nil, fmt.Errorf("parse module manifest %s: %w", candidate.file, err)
		}
		dependencies := candidate.dependencies(data)
		module := Module{
			ProjectID: project.ID, Ecosystem: candidate.ecosystem, RelRoot: normalizeRel(project.RelRoot), Root: project.Root,
			ManifestPath: candidate.file,
			Name:         strings.TrimSpace(candidate.read(data)), Dependencies: dependencies,
			Aliases: dependencyAliases(dependencies),
		}
		if candidate.ecosystem == EcosystemCargo {
			targets, libraryName, libraryID, targetErr := scanRustCrateTargets(project.Root, data)
			if targetErr != nil {
				return nil, fmt.Errorf("scan Cargo targets: %w", targetErr)
			}
			module.RustCrateTargets = targets
			module.RustLibraryCrateName = libraryName
			module.RustLibraryTargetID = libraryID
			module.rustTargetIndex = newRustCrateTargetIndex(module.RelRoot, targets)
		}
		if candidate.ecosystem == "npm" {
			module.Runtime = detectNPMRuntime(project.Root, data)
		}
		modules[candidate.ecosystem] = module
	}
	if _, exists := modules["npm"]; !exists && hasTypeScriptConfig(project.Root) {
		configPath := runtimeConfigPath(project.Root)
		modules["npm"] = Module{
			ProjectID: project.ID, Ecosystem: "npm", Root: project.Root,
			ManifestPath: filepath.Base(configPath), Runtime: detectNPMRuntime(project.Root, nil),
		}
	}
	if module, ok := modules[ecosystemPyPI]; ok {
		requirements, err := scanRequirements(project.Root)
		if err != nil {
			return nil, err
		}
		module.Dependencies = append(module.Dependencies, requirements...)
		modules[ecosystemPyPI] = module
	}
	return modules, nil
}

func hasTypeScriptConfig(root string) bool {
	info, err := os.Stat(runtimeConfigPath(root))
	return err == nil && !info.IsDir()
}

type moduleCandidate struct {
	file, ecosystem string
	read            func([]byte) string
	dependencies    func([]byte) []manifest.Spec
	validate        func([]byte) error
}

const ecosystemPyPI = "pypi"

var moduleCandidates = map[string]moduleCandidate{
	"go.mod":           {"go.mod", "go", parseLineValue("module "), manifest.ParseGoMod, validateGoMod},
	"package.json":     {"package.json", "npm", parseJSONName, manifest.ParsePackageJSON, validateJSON},
	"Cargo.toml":       {"Cargo.toml", EcosystemCargo, parseTOMLValue("name"), manifest.ParseCargoToml, validateTOML},
	"pyproject.toml":   {"pyproject.toml", ecosystemPyPI, parsePythonProjectName, manifest.ParsePyProject, validateTOML},
	"setup.py":         {"setup.py", ecosystemPyPI, parseSetupName, noDependencies, validateNonEmpty},
	"pom.xml":          {"pom.xml", "java", parseXMLValue("artifactId"), manifest.ParsePomXML, validateXML},
	"composer.json":    {"composer.json", "composer", parseJSONName, manifest.ParseComposerJSON, validateJSON},
	"build.gradle":     {"build.gradle", "java", parseGradleName, manifest.ParseGradleDependencies, validateNonEmpty},
	"build.gradle.kts": {"build.gradle.kts", "java", parseGradleName, manifest.ParseGradleDependencies, validateNonEmpty},
	"Gemfile":          {"Gemfile", "ruby", manifest.ParseGemfileName, manifest.ParseGemfile, validateNonEmpty},
	"mix.exs":          {"mix.exs", "elixir", manifest.ParseMixProjectName, manifest.ParseMixExs, validateNonEmpty},
}

// scanRequirements reads optional Python dependency supplements.
func scanRequirements(root string) ([]manifest.Spec, error) {
	data, err := os.ReadFile(filepath.Join(root, "requirements.txt"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read requirements.txt: %w", err)
	}
	return manifest.ParseRequirementsTxt(data), nil
}

// parseSetupName extracts the distribution name from a conventional setup call.
func parseSetupName(data []byte) string {
	pattern := regexp.MustCompile(`(?s)\bsetup\s*\(.*?\bname\s*=\s*["']([^"']+)["']`)
	match := pattern.FindSubmatch(data)
	if len(match) != 2 {
		return ""
	}
	return string(match[1])
}

// noDependencies returns no dependency entries for manifests without a dependency parser.
func noDependencies([]byte) []manifest.Spec { return nil }

// validateGoMod validates Go module syntax.
func validateGoMod(data []byte) error {
	_, err := modfile.Parse("go.mod", data, nil)
	return err
}

// validateJSON validates JSON manifest syntax.
func validateJSON(data []byte) error {
	if !json.Valid(data) {
		return fmt.Errorf("invalid JSON")
	}
	return nil
}

// validateTOML validates TOML manifest syntax.
func validateTOML(data []byte) error {
	var value map[string]any
	return toml.Unmarshal(data, &value)
}

// validateXML validates XML manifest syntax.
func validateXML(data []byte) error {
	var value struct {
		XMLName xml.Name
	}
	return xml.Unmarshal(data, &value)
}

// validateNonEmpty rejects empty text manifests.
func validateNonEmpty(data []byte) error {
	if strings.TrimSpace(string(data)) == "" {
		return fmt.Errorf("manifest is empty")
	}
	return nil
}

// ecosystemForLanguage maps parser languages to module ecosystems.
func ecosystemForLanguage(language string) string {
	switch strings.ToLower(language) {
	case "javascript", "typescript", "javascriptreact", "typescriptreact":
		return "npm"
	case "rust":
		return "cargo"
	case "python":
		return "pypi"
	case "java", "kotlin":
		return "java"
	case "php":
		return "composer"
	default:
		return strings.ToLower(language)
	}
}

// dependencyAliases indexes aliases declared by one module's dependencies.
func dependencyAliases(dependencies []manifest.Spec) map[string]string {
	aliases := make(map[string]string)
	for _, dependency := range dependencies {
		if dependency.Alias != "" {
			aliases[dependency.Path] = dependency.Alias
		}
	}
	return aliases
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
