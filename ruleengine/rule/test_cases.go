package rule

import (
	"fmt"
	"path/filepath"
	"strings"
)

// TestExpectation describes whether a rule fixture should produce a finding.
type TestExpectation string

const (
	// TestExpectMatch requires the fixture to produce a finding.
	TestExpectMatch TestExpectation = "match"
	// TestExpectNoMatch requires the fixture to produce no finding.
	TestExpectNoMatch TestExpectation = "no_match"
)

// RuleTestFile is one file in an embedded rule fixture.
type RuleTestFile struct {
	Path    string `yaml:"path" json:"path"`
	Content string `yaml:"content" json:"content"`
	Fixture string `yaml:"fixture,omitempty" json:"fixture,omitempty"`
}

// SharedFixtureRoot identifies the repository-owned reusable test source boundary.
const SharedFixtureRoot = "vulndemo"
const fixtureConflictError = "rule fixture must specify either content or fixture, not both"
const fixturePathError = "rule fixture must be a relative path within vulndemo"

// ValidateFixtureSource validates a shared fixture reference without reading the filesystem.
func ValidateFixtureSource(file RuleTestFile) error {
	if file.Fixture == "" {
		return nil
	}
	if file.Content != "" {
		return fmt.Errorf(fixtureConflictError)
	}
	path := filepath.ToSlash(file.Fixture)
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
	if filepath.IsAbs(file.Fixture) || filepath.VolumeName(file.Fixture) != "" ||
		clean != path || !strings.HasPrefix(path, SharedFixtureRoot+"/") {
		return fmt.Errorf(fixturePathError)
	}
	return nil
}

// RuleTestCase is an embedded positive or negative rule fixture.
type RuleTestCase struct {
	Name     string          `yaml:"name" json:"name"`
	Expect   TestExpectation `yaml:"expect" json:"expect"`
	Language string          `yaml:"language,omitempty" json:"language,omitempty"`
	Files    []RuleTestFile  `yaml:"files" json:"files"`
}

func validateRuleTestCases(current *Rule) error {
	seenCases := make(map[string]struct{}, len(current.TestCases))
	for index, testCase := range current.TestCases {
		name := strings.TrimSpace(testCase.Name)
		if name == "" {
			return fmt.Errorf("rule %q: test_cases[%d].name must not be empty", current.Name, index)
		}
		key := strings.ToLower(name)
		if _, exists := seenCases[key]; exists {
			return fmt.Errorf("rule %q: duplicate test case name %q", current.Name, name)
		}
		seenCases[key] = struct{}{}
		if testCase.Expect != TestExpectMatch && testCase.Expect != TestExpectNoMatch {
			return fmt.Errorf("rule %q: test case %q has unsupported expectation %q", current.Name, name, testCase.Expect)
		}
		if len(testCase.Files) == 0 {
			return fmt.Errorf("rule %q: test case %q requires at least one file", current.Name, name)
		}
		if err := validateRuleTestFiles(current.Name, name, testCase.Files); err != nil {
			return err
		}
		if current.GetLocate() == LocateNode && strings.TrimSpace(testCase.Language) == "" && len(current.Languages) != 1 {
			return fmt.Errorf("rule %q: NODE test case %q requires language when the rule does not declare exactly one language", current.Name, name)
		}
		if current.GetLocate() == LocateNode && strings.TrimSpace(testCase.Language) != "" && !testLanguageAllowed(current.Languages, testCase.Language) {
			return fmt.Errorf("rule %q: NODE test case %q language %q is outside the rule languages", current.Name, name, testCase.Language)
		}
	}
	return nil
}

func testLanguageAllowed(languages []string, language string) bool {
	if len(languages) == 0 {
		return true
	}
	for _, allowed := range languages {
		if strings.EqualFold(strings.TrimSpace(allowed), strings.TrimSpace(language)) {
			return true
		}
	}
	return false
}

func validateRuleTestFiles(ruleName, caseName string, files []RuleTestFile) error {
	seen := make(map[string]struct{}, len(files))
	for _, file := range files {
		if err := ValidateFixtureSource(file); err != nil {
			return err
		}
		path := filepath.ToSlash(strings.TrimSpace(file.Path))
		if path == "" || filepath.IsAbs(path) || filepath.VolumeName(path) != "" {
			return fmt.Errorf("rule %q: test case %q file path must be relative: %q", ruleName, caseName, path)
		}
		clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			return fmt.Errorf("rule %q: test case %q file path escapes the fixture root: %q", ruleName, caseName, path)
		}
		key := strings.ToLower(clean)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("rule %q: test case %q contains duplicate file path %q", ruleName, caseName, clean)
		}
		seen[key] = struct{}{}
	}
	return nil
}
