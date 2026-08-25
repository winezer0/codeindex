// Package tsalias builds the TypeScript path-alias context declared in tsconfig.json / jsconfig.json.
package tsalias

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Alias is a single alias entry in a paths mapping.
type Alias struct {
	AliasPrefix  string
	AliasSuffix  string
	TargetPrefix string
	TargetSuffix string
	Targets      []AliasTarget
	HasWildcard  bool
}

// AliasTarget is the target replacement value split around *.
type AliasTarget struct {
	Prefix string
	Suffix string
}

// Map is the alias context declared by a single tsconfig/jsconfig file.
type Map struct {
	Entries   []Alias
	BaseURL   string
	DirPrefix string
	RepoRoot  string
}

// Collection aggregates all alias contexts discovered in a repository.
type Collection struct {
	scopes []*Map
}

// Maps returns the internal alias mapping list, primarily for testing and read-only observation.
func (c *Collection) Maps() []*Map {
	if c == nil {
		return nil
	}
	return c.scopes
}

// FindForFile returns the alias context closest to relPath.
func (c *Collection) FindForFile(relPath string) *Map {
	if c == nil {
		return nil
	}
	relPath = filepath.ToSlash(relPath)
	for _, m := range c.scopes {
		if m.DirPrefix == "" {
			return m
		}
		if relPath == m.DirPrefix || strings.HasPrefix(relPath, m.DirPrefix+"/") {
			return m
		}
	}
	return nil
}

// Load scans a repository and builds the TypeScript path-alias context.
func Load(repoRoot string) *Collection {
	collection, _ := LoadContext(context.Background(), repoRoot)
	return collection
}

// LoadContext scans a repository for TypeScript path aliases while honoring
// cancellation during directory traversal.
func LoadContext(ctx context.Context, repoRoot string) (*Collection, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if repoRoot == "" {
		return nil, nil
	}
	var scopes []*Map
	skipDirs := map[string]struct{}{
		"node_modules": {},
		".git":         {},
		".hg":          {},
		".svn":         {},
		"vendor":       {},
		"build":        {},
		"dist":         {},
		"target":       {},
		".next":        {},
		".nuxt":        {},
	}

	err := filepath.WalkDir(repoRoot, func(p string, d fs.DirEntry, err error) error {
		if cancelErr := ctx.Err(); cancelErr != nil {
			return cancelErr
		}
		if shouldSkipAliasWalk(d, err, skipDirs) {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if name != "tsconfig.json" && name != "jsconfig.json" {
			return nil
		}
		dirRel, relErr := aliasDir(repoRoot, p)
		if relErr != nil {
			return nil
		}
		if m := parseConfigFile(p, dirRel, repoRoot); m != nil {
			scopes = append(scopes, m)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(scopes) == 0 {
		return nil, nil
	}
	sort.SliceStable(scopes, func(i, j int) bool {
		return len(scopes[i].DirPrefix) > len(scopes[j].DirPrefix)
	})
	return &Collection{scopes: scopes}, nil
}

func shouldSkipAliasWalk(d fs.DirEntry, err error, skipDirs map[string]struct{}) bool {
	if err != nil {
		return errors.Is(err, fs.ErrPermission) && d != nil && d.IsDir()
	}
	if d == nil || !d.IsDir() {
		return false
	}
	_, skip := skipDirs[d.Name()]
	return skip
}

func aliasDir(repoRoot, path string) (string, error) {
	rel, err := filepath.Rel(repoRoot, path)
	if err != nil {
		return "", err
	}
	dirRel := filepath.ToSlash(filepath.Dir(rel))
	if dirRel == "." {
		dirRel = ""
	}
	return dirRel, nil
}

func parseConfigFile(absPath, dirPrefix, repoRoot string) *Map {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil
	}
	var raw struct {
		CompilerOptions struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if err := json.Unmarshal(stripJSONC(data), &raw); err != nil {
		return nil
	}
	co := raw.CompilerOptions
	if co.BaseURL == "" && len(co.Paths) == 0 {
		return nil
	}
	m := &Map{
		BaseURL:   filepath.ToSlash(strings.TrimSpace(co.BaseURL)),
		DirPrefix: dirPrefix,
		RepoRoot:  repoRoot,
	}
	for pattern, targets := range co.Paths {
		if entry, ok := splitAlias(pattern, targets); ok {
			m.Entries = append(m.Entries, entry)
		}
	}
	sort.SliceStable(m.Entries, func(i, j int) bool {
		return len(m.Entries[i].AliasPrefix) > len(m.Entries[j].AliasPrefix)
	})
	return m
}

func splitAlias(pattern string, targets []string) (Alias, bool) {
	if len(targets) == 0 {
		return Alias{}, false
	}
	pStar := strings.Index(pattern, "*")
	a := Alias{HasWildcard: pStar != -1}
	if a.HasWildcard {
		a.AliasPrefix = pattern[:pStar]
		a.AliasSuffix = pattern[pStar+1:]
	} else {
		a.AliasPrefix = pattern
	}
	for _, target := range targets {
		t, ok := splitAliasTarget(pStar, target)
		if ok {
			a.Targets = append(a.Targets, t)
		}
	}
	if len(a.Targets) == 0 {
		return Alias{}, false
	}
	a.TargetPrefix = a.Targets[0].Prefix
	a.TargetSuffix = a.Targets[0].Suffix
	return a, true
}

func splitAliasTarget(patternStar int, target string) (AliasTarget, bool) {
	tStar := strings.Index(target, "*")
	if (patternStar == -1) != (tStar == -1) {
		return AliasTarget{}, false
	}
	if tStar == -1 {
		return AliasTarget{Prefix: target}, true
	}
	return AliasTarget{Prefix: target[:tStar], Suffix: target[tStar+1:]}, true
}

func stripJSONC(data []byte) []byte {
	out := make([]byte, 0, len(data))
	inString, escaped := false, false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = appendStringByte(out, c, &inString, &escaped)
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			continue
		}
		if c == '/' && i+1 < len(data) {
			next, ok := skipComment(data, &i)
			if ok {
				if next {
					out = append(out, '\n')
				}
				continue
			}
		}
		out = append(out, c)
	}
	return stripTrailingCommas(out)
}

func appendStringByte(out []byte, c byte, inString, escaped *bool) []byte {
	out = append(out, c)
	switch {
	case *escaped:
		*escaped = false
	case c == '\\':
		*escaped = true
	case c == '"':
		*inString = false
	}
	return out
}

func skipComment(data []byte, index *int) (emitNewline bool, ok bool) {
	i := *index
	switch data[i+1] {
	case '/':
		i += 2
		for i < len(data) && data[i] != '\n' {
			i++
		}
		*index = i
		return i < len(data), true
	case '*':
		i += 2
		for i < len(data) {
			if data[i] == '*' && i+1 < len(data) && data[i+1] == '/' {
				i++
				break
			}
			i++
		}
		*index = i
		return false, true
	default:
		return false, false
	}
}

func stripTrailingCommas(data []byte) []byte {
	out := make([]byte, 0, len(data))
	inString, escaped := false, false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = appendStringByte(out, c, &inString, &escaped)
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			continue
		}
		if c == ',' && commaBeforeCloser(data, i) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func commaBeforeCloser(data []byte, index int) bool {
	for j := index + 1; j < len(data); j++ {
		switch data[j] {
		case ' ', '\t', '\n', '\r':
			continue
		case '}', ']':
			return true
		default:
			return false
		}
	}
	return false
}
