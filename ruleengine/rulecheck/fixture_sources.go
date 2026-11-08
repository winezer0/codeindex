package rulecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

const (
	fixtureRootMissing  = "shared rule fixture root not found: %s"
	fixtureEscapeError  = "shared rule fixture escapes its source root: %s"
	fixtureSizeError    = "shared rule fixture exceeds the source limit: %s"
	fixtureParentPrefix = fixtureParentName + string(filepath.Separator)
	fixtureParentName   = ".."
	maxFixtureBytes     = 4 * 1024 * 1024
)

// FixtureSource loads inline data or an explicitly referenced shared test file.
func FixtureSource(file rule.RuleTestFile) ([]byte, error) {
	if err := rule.ValidateFixtureSource(file); err != nil {
		return nil, err
	}
	if file.Fixture == "" {
		return []byte(file.Content), nil
	}
	directory, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return sharedFixtureSource(directory, file.Fixture)
}

// sharedFixtureSource finds the nearest repository fixture boundary and enforces containment.
func sharedFixtureSource(directory, reference string) ([]byte, error) {
	for {
		root := filepath.Join(directory, rule.SharedFixtureRoot)
		info, err := os.Stat(root)
		if err == nil && info.IsDir() {
			return readSharedFixture(root, filepath.Join(directory, filepath.FromSlash(reference)))
		}
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return nil, fmt.Errorf(fixtureRootMissing, reference)
		}
		directory = parent
	}
}

// readSharedFixture rejects symlink escapes and oversized files before reading source.
func readSharedFixture(root, target string) ([]byte, error) {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	resolvedTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return nil, err
	}
	relative, err := filepath.Rel(resolvedRoot, resolvedTarget)
	if err != nil {
		return nil, err
	}
	if relative == fixtureParentName || strings.HasPrefix(relative, fixtureParentPrefix) || filepath.IsAbs(relative) {
		return nil, fmt.Errorf(fixtureEscapeError, target)
	}
	info, err := os.Stat(resolvedTarget)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxFixtureBytes {
		return nil, fmt.Errorf(fixtureSizeError, target)
	}
	return os.ReadFile(resolvedTarget)
}
