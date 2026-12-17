// Package testfixture resolves shared repository fixtures without assuming the test package's working directory.
package testfixture

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const vulnDemoRootEnvironment = "MGSAST_TEST_VULNDEMO_ROOT"

// Path returns a path below the shared vulndemo fixture root.
func Path(relative string) (string, error) {
	root := strings.TrimSpace(os.Getenv(vulnDemoRootEnvironment))
	if root == "" {
		_, sourceFile, _, ok := runtime.Caller(0)
		if !ok {
			return "", fmt.Errorf("testfixture: locate package source")
		}
		moduleRoot := filepath.Clean(filepath.Join(filepath.Dir(sourceFile), "..", ".."))
		for directory := moduleRoot; ; directory = filepath.Dir(directory) {
			candidate := filepath.Join(directory, "vulndemo")
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				root = candidate
				break
			}
			parent := filepath.Dir(directory)
			if parent == directory {
				break
			}
		}
	}
	if root == "" {
		return "", fmt.Errorf("testfixture: set %s to the shared vulndemo directory", vulnDemoRootEnvironment)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("testfixture: invalid %s directory %q", vulnDemoRootEnvironment, root)
	}
	return filepath.Join(root, filepath.FromSlash(relative)), nil
}
