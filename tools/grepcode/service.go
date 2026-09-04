package grepcode

import (
	"fmt"
	"path/filepath"
)

func errorsPathTraversal(path string) error {
	return fmt.Errorf("grep code: path outside repository root: %s", filepath.Clean(path))
}
