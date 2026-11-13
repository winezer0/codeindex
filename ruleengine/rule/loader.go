package rule

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// RuleSet is a unified rule set storing all loaded rules.
type RuleSet struct {
	Rules   []Rule
	Sources map[string]RuleSource `json:"sources,omitempty"`
}

// RuleSource records immutable source revisions alongside an execution snapshot.
type RuleSource struct {
	Origin          string `json:"origin"`
	Revision        string `json:"revision"`
	BuiltinRevision string `json:"builtin_revision,omitempty"`
}

// Loader is a rule loader that loads YAML rule files from the filesystem.
type Loader struct {
	paths []string // Rule file or directory path list
}

// LoadIssue records a single rule error that was skipped during tolerant loading.
type LoadIssue struct {
	Path     string
	RuleName string
	Err      error
}

// Error returns a human-readable text for the rule loading issue.
func (i LoadIssue) Error() string {
	return fmt.Sprintf("%s: rule %q: %v", i.Path, i.RuleName, i.Err)
}

// NewLoader creates a rule loader.
// paths can be individual files or directories. Directories are scanned recursively for all .yaml/.yml files.
func NewLoader(paths ...string) *Loader {
	return &Loader{paths: paths}
}

// Load loads all rule files and returns a unified rule set.
// Rules from multiple files are merged automatically, and Validate is called on each rule.
func (l *Loader) Load() (*RuleSet, error) {
	rs := &RuleSet{}
	seen := make(map[string]bool)
	for _, p := range l.paths {
		if err := l.loadPath(p, rs, seen); err != nil {
			return nil, fmt.Errorf("rule loader: %w", err)
		}
	}
	return rs, nil
}

// LoadTolerant loads rules and skips individual invalid rules.
func (l *Loader) LoadTolerant() (*RuleSet, []LoadIssue, error) {
	rs := &RuleSet{}
	seen := make(map[string]bool)
	var issues []LoadIssue
	for _, p := range l.paths {
		if err := l.loadPathTolerant(p, rs, seen, &issues); err != nil {
			return nil, issues, fmt.Errorf("rule loader: %w", err)
		}
	}
	return rs, issues, nil
}

// loadPath loads a single path (file or directory).
func (l *Loader) loadPath(path string, rs *RuleSet, seen map[string]bool) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if info.IsDir() {
		return l.loadDir(path, rs, seen)
	}
	return l.loadFile(path, rs, seen)
}

// loadPathTolerant loads a single path with fault tolerance.
func (l *Loader) loadPathTolerant(path string, rs *RuleSet, seen map[string]bool, issues *[]LoadIssue) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if info.IsDir() {
		return l.loadDirTolerant(path, rs, seen, issues)
	}
	return l.loadFileTolerant(path, rs, seen, issues)
}

// loadDir recursively scans a directory for YAML rule files.
func (l *Loader) loadDir(dir string, rs *RuleSet, seen map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read dir %s: %w", dir, err)
	}
	for _, entry := range entries {
		fullPath := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			if err := l.loadDir(fullPath, rs, seen); err != nil {
				return err
			}
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext == ".yaml" || ext == ".yml" {
			if err := l.loadFile(fullPath, rs, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

// loadDirTolerant recursively loads YAML rule files from a directory with fault tolerance.
func (l *Loader) loadDirTolerant(dir string, rs *RuleSet, seen map[string]bool, issues *[]LoadIssue) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read dir %s: %w", dir, err)
	}
	for _, entry := range entries {
		fullPath := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			if err := l.loadDirTolerant(fullPath, rs, seen, issues); err != nil {
				return err
			}
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext == ".yaml" || ext == ".yml" {
			if err := l.loadFileTolerant(fullPath, rs, seen, issues); err != nil {
				return err
			}
		}
	}
	return nil
}

// loadFile loads a single YAML rule file.
func (l *Loader) loadFile(path string, rs *RuleSet, seen map[string]bool) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("abs %s: %w", path, err)
	}
	if seen[absPath] {
		return nil
	}
	seen[absPath] = true

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	docNum := 0
	for {
		docNum++
		var doc RuleFile
		if err := decoder.Decode(&doc); err != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("yaml decode %s (document %d): %w", absPath, docNum, err)
		}
		for i := range doc.Rules {
			if err := doc.Rules[i].Validate(); err != nil {
				return fmt.Errorf("%s: rule %q: %w", absPath, doc.Rules[i].Name, err)
			}
			rs.Rules = append(rs.Rules, doc.Rules[i])
		}
	}
	return nil
}

// loadFileTolerant loads a single YAML rule file with fault tolerance.
func (l *Loader) loadFileTolerant(path string, rs *RuleSet, seen map[string]bool, issues *[]LoadIssue) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("abs %s: %w", path, err)
	}
	if seen[absPath] {
		return nil
	}
	seen[absPath] = true

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	docNum := 0
	for {
		docNum++
		var doc RuleFile
		if err := decoder.Decode(&doc); err != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("yaml decode %s (document %d): %w", absPath, docNum, err)
		}
		appendValidRules(rs, absPath, doc.Rules, issues)
	}
	return nil
}

// appendValidRules appends valid rules and records invalid ones.
func appendValidRules(rs *RuleSet, path string, rules []Rule, issues *[]LoadIssue) {
	for i := range rules {
		if err := rules[i].Validate(); err != nil {
			*issues = append(*issues, LoadIssue{Path: path, RuleName: rules[i].Name, Err: err})
			continue
		}
		rs.Rules = append(rs.Rules, rules[i])
	}
}

// Count returns the total number of rules.
func (rs *RuleSet) Count() int {
	return len(rs.Rules)
}
