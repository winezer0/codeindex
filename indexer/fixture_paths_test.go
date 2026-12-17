package indexer_test

import (
	"path/filepath"

	"github.com/winezer0/codeindex/internal/testfixture"
)

var vulnDemoRoot = func() string {
	root, err := testfixture.Path("")
	if err != nil {
		panic(err)
	}
	return filepath.Clean(root)
}()

func otherFixturePath(name string) string {
	return filepath.Join(vulnDemoRoot, "others", name)
}
