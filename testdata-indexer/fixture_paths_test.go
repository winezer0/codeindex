package testdata_indexer_test

import (
	"path/filepath"
	"strings"
)

const vulnDemoRoot = `C:\ISEC\Deving\mgcodesec\vulndemo`

func easyFixturePath(names ...string) string {
	parts := append([]string{vulnDemoRoot, "easy"}, names...)
	for i := 2; i < len(parts); i++ {
		parts[i] = filepath.FromSlash(parts[i])
	}
	return filepath.Join(parts...)
}

func otherFixturePath(names ...string) string {
	parts := append([]string{vulnDemoRoot, "others"}, names...)
	for i := 2; i < len(parts); i++ {
		parts[i] = filepath.FromSlash(parts[i])
	}
	return filepath.Join(parts...)
}

// simpleFixturePath returns a path under the shared simple fixture tree.
func simpleFixturePath(names ...string) string {
	parts := append([]string{vulnDemoRoot, "simple"}, names...)
	for i := 2; i < len(parts); i++ {
		parts[i] = filepath.FromSlash(parts[i])
	}
	return filepath.Join(parts...)
}

func fixturePath(name string) string {
	switch strings.ToLower(name) {
	case "c", "cpp", "cs", "dart", "go", "groovy", "java", "js", "kotlin", "php", "python", "ruby", "rust", "scala", "ts":
		return easyFixturePath(name)
	default:
		return otherFixturePath(name)
	}
}
