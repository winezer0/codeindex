// Package builtin publishes the default, read-only rule bundle.
package builtin

import (
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"strings"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"gopkg.in/yaml.v3"

	"github.com/winezer0/parser/contenthash"
)

//go:embed */*.yaml
var definitions embed.FS

const invalidBundle = "builtin rule %s: expected exactly one definition"

// Load returns a detached bundle, optionally restricted to language buckets.
func Load(languages ...string) (*rule.RuleSet, error) {
	entries, err := List()
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	for _, language := range languages {
		selected[language] = true
	}
	result := &rule.RuleSet{}
	for _, entry := range entries {
		include := len(selected) == 0
		if len(entry.Rule.Languages) == 0 {
			include = include || selected["any"]
		}
		for _, language := range entry.Rule.Languages {
			include = include || selected[language]
		}
		if include {
			result.Rules = append(result.Rules, entry.Rule)
		}
	}
	return result.Clone(), nil
}

// Digest identifies the complete embedded bundle by stable IDs and byte revisions.
func Digest() (string, error) {
	entries, err := List()
	if err != nil {
		return "", err
	}
	hash := contenthash.New()
	for _, entry := range entries {
		hash.Write([]byte(entry.Rule.ID + "\x00" + entry.Revision + "\n"))
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// List reads validated definitions and derives revisions from the published bytes.
func List() ([]rule.CatalogEntry, error) {
	entries := make([]rule.CatalogEntry, 0)
	err := fs.WalkDir(definitions, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		data, err := definitions.ReadFile(path)
		if err != nil {
			return err
		}
		var document rule.RuleFile
		if err := yaml.Unmarshal(data, &document); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if len(document.Rules) != 1 {
			return fmt.Errorf(invalidBundle, path)
		}
		sum := contenthash.Sum256(data)
		entries = append(entries, rule.CatalogEntry{Rule: document.Rules[0], Origin: rule.OriginBuiltin, Revision: hex.EncodeToString(sum[:])})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rule.MergeCatalogs(entries, nil, true, nil)
}
