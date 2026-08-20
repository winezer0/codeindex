package scope

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProjectID(t *testing.T) {
	tests := []struct {
		name string
		root string
		path string
		want string
	}{
		{name: "root", root: `C:\repo`, path: `C:\repo`, want: "."},
		{name: "nested", root: `C:\repo`, path: `C:\repo\services\api`, want: "services/api"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ProjectID(test.root, test.path)
			if err != nil || got != test.want {
				t.Fatalf("ProjectID() = %q, %v; want %q", got, err, test.want)
			}
		})
	}
}

func TestScopeIDDeterministicAndDistinct(t *testing.T) {
	first, err := BuildScopeID("workspace", "repo", ".")
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildScopeID("workspace", "repo", "services/api")
	if err != nil {
		t.Fatal(err)
	}
	if first == second || len(first) != len("s_")+12 {
		t.Fatalf("scope IDs are not compact and distinct: %q, %q", first, second)
	}
}

func TestRepositoryIDCanonicalizesWindowsRootCase(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows filesystem identity only")
	}
	root := t.TempDir()
	first, err := BuildRepositoryID("workspace", root, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildRepositoryID("workspace", strings.ToUpper(root), "")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("case-variant repository roots produced different IDs: %q != %q", first, second)
	}
}

func TestRepositoryFilePathRejectsOutsideRoot(t *testing.T) {
	if _, err := RepositoryFilePath(`C:\repo`, `C:\other\main.go`); err == nil {
		t.Fatal("expected outside path to be rejected")
	}
}

func TestNormalizeRepositoryPathRejectsAbsoluteAndParentPaths(t *testing.T) {
	for _, value := range []string{`C:\repo\main.go`, `\\server\share\repo\main.go`, `/repo/main.go`, `../main.go`, `src/../main.go`, `.`} {
		if _, err := NormalizeRepositoryPath(value); err == nil {
			t.Fatalf("NormalizeRepositoryPath(%q) accepted an invalid path", value)
		}
	}
	got, err := NormalizeRepositoryPath(`src\\./main.go`)
	if err != nil || got != "src/main.go" {
		t.Fatalf("NormalizeRepositoryPath() = %q, %v", got, err)
	}
}

func TestRepositoryFilePathResolvesSymlinkInsideRoot(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, "src")
	if err := os.Mkdir(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(targetDir, "main.go")
	if err := os.WriteFile(target, []byte("package src\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias.go")
	if err := os.Symlink(target, alias); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}
	got, err := RepositoryFilePath(root, alias)
	if err != nil || got != "src/main.go" {
		t.Fatalf("RepositoryFilePath(symlink) = %q, %v", got, err)
	}
}

func TestRepositoryFilePathPreservesCaseInRelativePath(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Main.go")
	if err := os.WriteFile(path, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := RepositoryFilePath(root, path)
	if err != nil || got != "Main.go" {
		t.Fatalf("RepositoryFilePath() = %q, %v; want Main.go", got, err)
	}
}
