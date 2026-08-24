package pkgindex

import (
	"bufio"
	"io"
	"os"
	"strings"
)

const maxPackageScanLineBytes = 64 * 1024
const maxPackageScanBytes = 1 * 1024 * 1024

// scanGoFile extracts the package name from a Go source file.
func (idx *PackageIndex) scanGoFile(path string) string {
	return scanSourceLines(path, func(line string) (string, bool) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			return "", false
		}
		if strings.HasPrefix(line, "package ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "package ")), true
		}
		// Stop at non-package declarations (package must be the first meaningful statement)
		return "", true
	})
}

// scanJavaFile extracts the package name from a Java source file.
func (idx *PackageIndex) scanJavaFile(path string) string {
	return scanSourceLines(path, func(line string) (string, bool) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "import ") {
			return "", false
		}
		if strings.HasPrefix(line, "package ") {
			pkg := strings.TrimSpace(strings.TrimPrefix(line, "package "))
			return strings.TrimSuffix(pkg, ";"), true
		}
		// Stop at non-package/import declarations
		return "", true
	})
}

// scanPackageDeclFile extracts the package name from a file with package/namespace declarations.
func scanPackageDeclFile(path, prefix, suffix string) string {
	return scanSourceLines(path, func(line string) (string, bool) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") || line == "<?php" {
			return "", false
		}
		if !strings.HasPrefix(line, prefix) {
			return "", false
		}
		pkg := strings.TrimSpace(strings.TrimPrefix(line, prefix))
		if suffix != "" {
			pkg = strings.TrimSuffix(pkg, suffix)
		}
		pkg = strings.TrimSuffix(pkg, ";")
		pkg = strings.TrimSpace(pkg)
		return strings.ReplaceAll(pkg, "\\", "."), true
	})
}

// scanCSharpNamespaceFile extracts the namespace declaration from a C# source file.
func scanCSharpNamespaceFile(path string) string {
	return scanSourceLines(path, func(line string) (string, bool) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "using ") {
			return "", false
		}
		if !strings.HasPrefix(line, "namespace ") {
			return "", false
		}
		ns := strings.TrimSpace(strings.TrimPrefix(line, "namespace "))
		ns = strings.TrimSuffix(ns, "{")
		ns = strings.TrimSuffix(ns, ";")
		return strings.TrimSpace(ns), true
	})
}

func scanSourceLines(path string, visit func(string) (string, bool)) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()

	scanner := bufio.NewScanner(io.LimitReader(file, maxPackageScanBytes))
	scanner.Buffer(make([]byte, 4096), maxPackageScanLineBytes)
	for scanner.Scan() {
		if result, done := visit(scanner.Text()); done {
			return result
		}
	}
	return ""
}
