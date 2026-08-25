// Package manifest parses dependency manifests and produces module pre-context.
package manifest

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// Spec represents a single dependency entry parsed from a manifest file.
type Spec struct {
	Ecosystem string
	Path      string
	Version   string
	Indirect  bool
	Replace   string
	Line      int
	Alias     string
}

// ScanRoot scans the repository root for known dependency manifests and returns the dependency descriptions.
func ScanRoot(absRoot string) []Spec {
	return ScanProject(absRoot)
}

// ScanRootContext scans dependency manifests while honoring cancellation
// between manifest reads and parser stages.
func ScanRootContext(ctx context.Context, absRoot string) ([]Spec, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var allSpecs []Spec
	for _, scan := range []func() []Spec{
		func() []Spec {
			if data, err := os.ReadFile(filepath.Join(absRoot, "go.mod")); err == nil {
				return ParseGoMod(data)
			}
			return nil
		},
		func() []Spec {
			if data, err := os.ReadFile(filepath.Join(absRoot, "package.json")); err == nil {
				return ParsePackageJSON(data)
			}
			return nil
		},
		func() []Spec {
			if data, err := os.ReadFile(filepath.Join(absRoot, "requirements.txt")); err == nil {
				return ParseRequirementsTxt(data)
			}
			return nil
		},
		func() []Spec {
			if data, err := os.ReadFile(filepath.Join(absRoot, "pyproject.toml")); err == nil {
				return ParsePyProject(data)
			}
			return nil
		},
		func() []Spec {
			if data, err := os.ReadFile(filepath.Join(absRoot, "Cargo.toml")); err == nil {
				return ParseCargoToml(data)
			}
			return nil
		},
		func() []Spec {
			if data, err := os.ReadFile(filepath.Join(absRoot, "pom.xml")); err == nil {
				return ParsePomXML(data)
			}
			return nil
		},
		func() []Spec {
			if data, err := os.ReadFile(filepath.Join(absRoot, "composer.json")); err == nil {
				return ParseComposerJSON(data)
			}
			return nil
		},
	} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		allSpecs = append(allSpecs, scan()...)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return allSpecs, nil
}

// ScanProject scans one project root for dependency manifests.
func ScanProject(absRoot string) []Spec {
	var allSpecs []Spec
	if data, err := os.ReadFile(filepath.Join(absRoot, "go.mod")); err == nil {
		allSpecs = append(allSpecs, ParseGoMod(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "package.json")); err == nil {
		allSpecs = append(allSpecs, ParsePackageJSON(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "requirements.txt")); err == nil {
		allSpecs = append(allSpecs, ParseRequirementsTxt(data)...)
	} else if data, err := os.ReadFile(filepath.Join(absRoot, "pyproject.toml")); err == nil {
		allSpecs = append(allSpecs, ParsePyProject(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "Cargo.toml")); err == nil {
		allSpecs = append(allSpecs, ParseCargoToml(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "pom.xml")); err == nil {
		allSpecs = append(allSpecs, ParsePomXML(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "composer.json")); err == nil {
		allSpecs = append(allSpecs, ParseComposerJSON(data)...)
	}
	for _, name := range []string{"build.gradle", "build.gradle.kts"} {
		if data, err := os.ReadFile(filepath.Join(absRoot, name)); err == nil {
			allSpecs = append(allSpecs, ParseGradleDependencies(data)...)
		}
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "Gemfile")); err == nil {
		allSpecs = append(allSpecs, ParseGemfile(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "mix.exs")); err == nil {
		allSpecs = append(allSpecs, ParseMixExs(data)...)
	}
	return allSpecs
}

// ModuleNodeID generates the canonical ToNode ID for a module node.
func ModuleNodeID(ecosystem, path, version string) string {
	return basetypes.ToNode{
		NodeKind:   basetypes.KindModule,
		Name:       basetypes.ShortModuleName(path),
		PkgName:    path,
		Language:   ecosystem,
		Version:    version,
		IsResolved: true,
	}.ToNodeID()
}

func moduleNodeID(ecosystem, path, version string) string {
	return ModuleNodeID(ecosystem, path, version)
}

func shortName(path string) string {
	if path == "" {
		return ""
	}
	parts := strings.Split(path, "/")
	last := parts[len(parts)-1]
	if isMajorVersionSegment(last) && len(parts) >= 2 {
		return parts[len(parts)-2]
	}
	return last
}

func isMajorVersionSegment(s string) bool {
	if len(s) < 2 || s[0] != 'v' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
