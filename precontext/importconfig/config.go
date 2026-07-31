// Package importconfig loads repository import-name overrides.
package importconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
	"gopkg.in/yaml.v3"
)

const fileName = ".codeindex.imports.yaml"

// Entry maps one language import path to the declared package or module name.
type Entry struct {
	Language    string `yaml:"language"`
	ImportPath  string `yaml:"import_path"`
	PackageName string `yaml:"package_name"`
}

type document struct {
	Imports []Entry `yaml:"imports"`
}

// Overrides stores import names grouped by language.
type Overrides struct {
	byLanguage map[string]map[string]string
}

// Names returns import names for one language as parser context data.
func (o Overrides) Names(language string) basetypes.ImportNames {
	return basetypes.ImportNames{ByPath: o.byLanguage[strings.ToLower(language)]}
}

// Has reports whether an explicit user override exists for an import.
func (o Overrides) Has(language, importPath string) bool {
	_, ok := o.PackageName(language, importPath)
	return ok
}

// PackageName returns the configured declared package name for an import.
func (o Overrides) PackageName(language, importPath string) (string, bool) {
	name, ok := o.Names(language).ByPath[importPath]
	return name, ok && name != ""
}

// Load reads root/.codeindex.imports.yaml and returns mappings keyed by language and path.
func Load(root string) (Overrides, error) {
	data, err := os.ReadFile(filepath.Join(root, fileName))
	if os.IsNotExist(err) {
		return Overrides{byLanguage: map[string]map[string]string{}}, nil
	}
	if err != nil {
		return Overrides{}, err
	}
	var doc document
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return Overrides{}, err
	}
	return buildMappings(doc.Imports)
}

func buildMappings(entries []Entry) (Overrides, error) {
	out := make(map[string]map[string]string)
	for _, entry := range entries {
		language := strings.ToLower(strings.TrimSpace(entry.Language))
		path := strings.TrimSpace(entry.ImportPath)
		name := strings.TrimSpace(entry.PackageName)
		if language == "" || path == "" || name == "" {
			return Overrides{}, fmt.Errorf("import override requires language, import_path, and package_name")
		}
		if out[language] == nil {
			out[language] = make(map[string]string)
		}
		if _, exists := out[language][path]; exists {
			return Overrides{}, fmt.Errorf("duplicate import override for %s:%s", language, path)
		}
		out[language][path] = name
	}
	return Overrides{byLanguage: out}, nil
}
