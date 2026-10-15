package indexer_test

import (
	"path/filepath"
	"runtime"
)

var vulnDemoRoot = func() string {
	_, currentFile, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", "..", "vulndemo"))
}()

func otherFixturePath(name string) string {
	return filepath.Join(vulnDemoRoot, "others", name)
}
