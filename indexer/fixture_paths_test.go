package indexer_test

import "path/filepath"

const vulnDemoRoot = `C:\ISEC\Deving\mgcodesec\vulndemo`

func otherFixturePath(name string) string {
	return filepath.Join(vulnDemoRoot, "others", name)
}
