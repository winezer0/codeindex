package manifest

import (
	"regexp"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// ParsePyProject parses a Python project's pyproject.toml configuration
// file, extracting all dependencies into a list of Spec structs.
// Supports both mainstream styles:
// 1. PEP 621 standard: dependencies array under [project].
// 2. Poetry style: [tool.poetry.dependencies] table.
// Optional-dependency groups ([project.optional-dependencies]) store the
// group name in the Replace field, reusing the same convention as NPM dev
// deps so dependencies can be filtered by group later.
//
// Version constraints are preserved as-is: PEP 440 syntax and Poetry ^/~
// ranges are not normalized. The authoritative locked version is maintained
// in lock files (poetry.lock, uv.lock, requirements.txt); a future parser
// can read lock files to substitute the real version.
func ParsePyProject(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		Project struct {
			Dependencies         []string            `toml:"dependencies"`
			OptionalDependencies map[string][]string `toml:"optional-dependencies"`
		} `toml:"project"`
		Tool struct {
			Poetry struct {
				Dependencies    map[string]any `toml:"dependencies"`
				DevDependencies map[string]any `toml:"dev-dependencies"`
			} `toml:"poetry"`
		} `toml:"tool"`
	}
	if err := toml.Unmarshal(source, &manifest); err != nil {
		return nil
	}

	var specs []Spec
	// PEP 621 dependencies: list of `name<spec>` strings.
	for _, dep := range manifest.Project.Dependencies {
		name, version := splitPEP508(dep)
		if name == "" {
			continue
		}
		specs = append(specs, Spec{
			Ecosystem: "pypi",
			Path:      name,
			Version:   version,
		})
	}
	// PEP 621 optional groups: each group name lands on Replace so
	// agents can scope by group later. Sorted within each group for
	// determinism.
	groupNames := make([]string, 0, len(manifest.Project.OptionalDependencies))
	for g := range manifest.Project.OptionalDependencies {
		groupNames = append(groupNames, g)
	}
	sort.Strings(groupNames)
	for _, group := range groupNames {
		entries := manifest.Project.OptionalDependencies[group]
		groupSpecs := make([]Spec, 0, len(entries))
		for _, dep := range entries {
			name, version := splitPEP508(dep)
			if name == "" {
				continue
			}
			groupSpecs = append(groupSpecs, Spec{
				Ecosystem: "pypi",
				Path:      name,
				Version:   version,
				Indirect:  true,
				Replace:   group,
			})
		}
		sort.Slice(groupSpecs, func(i, j int) bool {
			return groupSpecs[i].Path < groupSpecs[j].Path
		})
		specs = append(specs, groupSpecs...)
	}
	// Poetry shape: name → spec (string or table). When a table is
	// given we take its `version` field, when a bare string we keep
	// it verbatim.
	specs = append(specs, poetryBlock(manifest.Tool.Poetry.Dependencies, "")...)
	specs = append(specs, poetryBlock(manifest.Tool.Poetry.DevDependencies, "dev")...)
	return specs
}

// poetryBlock parses a [tool.poetry.*-dependencies] table from a Poetry
// configuration and converts it to a Spec dependency list.
// Poetry is the mainstream Python dependency-management & packaging tool,
// comparable to pip + setuptools + virtualenv.
// Dependency values support two forms: a bare version string, or an inline
// table with a version field (e.g. requests = { version = "^2.0", extras =
// ["socks"] }) — the version is extracted from the inline table.
// kind: marks the dependency type, distinguishing production from dev deps.
func poetryBlock(deps map[string]any, kind string) []Spec {
	if len(deps) == 0 {
		return nil
	}
	out := make([]Spec, 0, len(deps))
	for name, raw := range deps {
		if name == "python" {
			// `python = "^3.10"` is a Python interpreter
			// constraint, not a dependency. Skip.
			continue
		}
		var version string
		switch v := raw.(type) {
		case string:
			version = v
		case map[string]any:
			if s, ok := v["version"].(string); ok {
				version = s
			}
		}
		out = append(out, Spec{
			Ecosystem: "pypi",
			Path:      name,
			Version:   version,
			Indirect:  kind != "",
			Replace:   kind,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

// pep508Re splits a PEP 508 dependency string into package name and
// version constraint.
// Examples:
// requests>=2.0   → name: requests, constraint: >=2.0
// flask[async]==2.0.0 → name: flask, constraint: ==2.0.0
// numpy            → name: numpy, constraint: (empty)
// Environment markers (e.g. pkg; python_version<'3.9') and URL-style
// installs (pkg @ https://...) are discarded — they describe install
// environment and source, not core identity information for the graph.
var pep508Re = regexp.MustCompile(`^([A-Za-z0-9_.\-]+)`)

// splitPEP508 parses a PEP 508 Python dependency string, splitting it into
// package name and version constraint.
// Processing logic:
// 1. Truncate at ';' to drop environment markers.
// 2. Truncate at ' @ ' to drop URL-style install addresses.
// 3. Remove the [...] extras identifier.
// Finally, a regex extracts the plain package name and the remainder is
// returned as the version constraint string.
func splitPEP508(dep string) (name, version string) {
	dep = strings.TrimSpace(dep)
	// Drop environment markers and URL specs at the first ';' / ' @ '.
	if idx := strings.Index(dep, ";"); idx >= 0 {
		dep = strings.TrimSpace(dep[:idx])
	}
	if idx := strings.Index(dep, " @ "); idx >= 0 {
		dep = strings.TrimSpace(dep[:idx])
	}
	// Drop extras (the `[group]` suffix).
	if idx := strings.Index(dep, "["); idx >= 0 {
		end := strings.Index(dep, "]")
		if end < 0 {
			return "", ""
		}
		dep = strings.TrimSpace(dep[:idx]) + strings.TrimSpace(dep[end+1:])
	}
	m := pep508Re.FindString(dep)
	if m == "" {
		return "", ""
	}
	name = m
	version = strings.TrimSpace(dep[len(m):])
	return name, version
}
