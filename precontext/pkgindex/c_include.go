package pkgindex

import (
	"path/filepath"
	"strings"
)

// cIncludePackageName derives the include package name from a C/C++ header or source file path.
func (idx *PackageIndex) cIncludePackageName(relDir, fileName string) string {
	base := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	pkg := idx.dirToPkg(filepath.ToSlash(filepath.Join(relDir, base)))
	pkg = strings.TrimPrefix(pkg, "src.")
	pkg = strings.TrimPrefix(pkg, "include.")
	return pkg
}

// trimCIncludeExt strips common C/C++ include file extensions.
func trimCIncludeExt(importPath string) string {
	for _, ext := range []string{".h", ".hh", ".hpp", ".hxx", ".c", ".cc", ".cpp", ".cxx"} {
		if strings.HasSuffix(importPath, ext) {
			return strings.TrimSuffix(importPath, ext)
		}
	}
	return importPath
}
