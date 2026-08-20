package graph_store

import (
	"encoding/json"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

type goListPackage struct {
	Dir          string
	GoFiles      []string
	CgoFiles     []string
	TestGoFiles  []string
	XTestGoFiles []string
}

// scanModuleKindUsage 统计当前 Go module 包源码中的 kind 常量引用。
// 入参 repoRoot 是 module 根目录，declared 是声明集合；返回按名称统计的引用次数和扫描错误。
func scanModuleKindUsage(repoRoot string, declared []kindDecl) (map[string]int, error) {
	files, err := moduleGoFiles(repoRoot)
	if err != nil {
		return nil, err
	}
	declaringFiles := make(map[string]string, len(declared))
	declaredNames := make(map[string]bool, len(declared))
	for _, item := range declared {
		declaringFiles[item.Name] = filepath.Clean(item.Path)
		declaredNames[item.Name] = true
	}
	usage := make(map[string]int, len(declared))
	for _, path := range files {
		if strings.HasSuffix(filepath.ToSlash(path), "/parity_audit_test.go") {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		countKindIdentifiers(path, data, declaredNames, declaringFiles, usage)
	}
	return usage, nil
}

// moduleGoFiles 返回 `go list ./...` 识别出的当前 module 源码和测试文件。
// 入参 repoRoot 是 module 根目录；返回去重后的绝对路径和 go list 错误。
func moduleGoFiles(repoRoot string) ([]string, error) {
	cmd := exec.Command("go", "list", "-json", "./...")
	cmd.Dir = repoRoot
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	files := make(map[string]bool)
	decoder := json.NewDecoder(stdout)
	for decoder.More() {
		var pkg goListPackage
		if err := decoder.Decode(&pkg); err != nil {
			_ = cmd.Wait()
			return nil, err
		}
		groups := [][]string{pkg.GoFiles, pkg.CgoFiles, pkg.TestGoFiles, pkg.XTestGoFiles}
		for _, group := range groups {
			for _, name := range group {
				files[filepath.Join(pkg.Dir, name)] = true
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		// Worktrees and isolated test modfiles can make dependency resolution
		// unavailable even though the source tree itself is scannable. Fall back
		// to a direct source walk so this audit remains independent of module
		// replacement paths.
		return walkModuleGoFiles(repoRoot)
	}
	out := make([]string, 0, len(files))
	for path := range files {
		out = append(out, path)
	}
	sort.Strings(out)
	return out, nil
}

func walkModuleGoFiles(repoRoot string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(repoRoot, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "vendor", ".worktrees":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func countKindIdentifiers(path string, data []byte, declared map[string]bool, declaringFiles map[string]string, usage map[string]int) {
	fset := token.NewFileSet()
	file := fset.AddFile(path, fset.Base(), len(data))
	var lexer scanner.Scanner
	lexer.Init(file, data, nil, 0)
	seen := make(map[string]bool)
	for {
		_, tok, literal := lexer.Scan()
		if tok == token.EOF {
			return
		}
		if tok != token.IDENT || !declared[literal] || seen[literal] {
			continue
		}
		if filepath.Clean(path) == declaringFiles[literal] {
			continue
		}
		seen[literal] = true
		usage[literal]++
	}
}

func TestCountKindIdentifiers(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		source    string
		declaring map[string]string
		want      map[string]int
	}{
		{name: "counts each code identifier once per file", path: "consumer.go", source: "package sample\nvar _ = EdgeCalls\nvar _ = EdgeCalls\n", declaring: map[string]string{"EdgeCalls": "kinds.go"}, want: map[string]int{"EdgeCalls": 1}},
		{name: "ignores comments strings and declaration file", path: "kinds.go", source: "package sample\n// EdgeCalls\nvar _ = `EdgeCalls`\nconst EdgeCalls = 1\n", declaring: map[string]string{"EdgeCalls": "kinds.go"}, want: map[string]int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			usage := make(map[string]int)
			countKindIdentifiers(tc.path, []byte(tc.source), map[string]bool{"EdgeCalls": true}, tc.declaring, usage)
			if !reflect.DeepEqual(usage, tc.want) {
				t.Fatalf("usage = %v, want %v", usage, tc.want)
			}
		})
	}
}
