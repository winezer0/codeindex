package pkgindex

import (
	"path/filepath"
	"strings"
)

// cIncludePackageName 根据 C/C++ 头文件或源文件路径推导 include 包名。
func (idx *PackageIndex) cIncludePackageName(relDir, fileName string) string {
	base := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	pkg := idx.dirToPkg(filepath.ToSlash(filepath.Join(relDir, base)))
	pkg = strings.TrimPrefix(pkg, "src.")
	pkg = strings.TrimPrefix(pkg, "include.")
	return pkg
}

// trimCIncludeExt 去除 C/C++ include 常见文件后缀。
func trimCIncludeExt(importPath string) string {
	for _, ext := range []string{".h", ".hh", ".hpp", ".hxx", ".c", ".cc", ".cpp", ".cxx"} {
		if strings.HasSuffix(importPath, ext) {
			return strings.TrimSuffix(importPath, ext)
		}
	}
	return importPath
}
