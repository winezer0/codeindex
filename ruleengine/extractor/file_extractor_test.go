package extractor

import (
	"os"
	"path/filepath"
	"testing"
)

// testSourceCode exact line mapping:
// 1:  package main
// 2:  (empty)
// 3:  import (
// 4:  	"fmt"
// 5:  	"os"
// 6:  )
// 7:  (empty)
// 8:  func main() {
// 9:  	// read parameters from environment variables
// 10: 	name := os.Getenv("NAME")
// 11: 	if name == "" {
// 12: 		name = "World"
// 13: 	}
// 14: 	greeting := fmt.Sprintf("Hello, %s!", name)
// 15: 	fmt.Println(greeting)
// 16: }
// 17: (empty)
// 18: func add(a, b int) int {
// 19: 	return a + b
// 20: }
const testSourceCode = `package main

import (
	"fmt"
	"os"
)

func main() {
	// Read parameters from environment variables
	name := os.Getenv("NAME")
	if name == "" {
		name = "World"
	}
	greeting := fmt.Sprintf("Hello, %s!", name)
	fmt.Println(greeting)
}

func add(a, b int) int {
	return a + b
}
`

func writeTestFile(t *testing.T, dir string) string {
	t.Helper()
	filePath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(filePath, []byte(testSourceCode), 0644); err != nil {
		t.Fatalf("write test file failed: %v", err)
	}
	return filePath
}

func TestNewFileExtractor(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir)

	ext := NewFileExtractor(dir, DefaultOptions())
	if ext == nil {
		t.Fatal("NewFileExtractor returned nil")
	}
}

// TestContextRangeBounds checks limits, physical EOF and unknown public coordinates.
func TestContextRangeBounds(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "source.go"), []byte("one\r\n\r\nthree\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ext := NewFileExtractor(root, ExtractOptions{ContextLines: 2, MaxLines: 10})
	for _, tt := range []struct {
		name       string
		start, end int
		want       SourceExcerpt
		invalid    bool
	}{
		{"EOF", 3, 3, SourceExcerpt{1, 3, "one\n\nthree"}, false},
		{"unknown", 0, 0, SourceExcerpt{}, true},
		{"negative", -1, 1, SourceExcerpt{}, true},
		{"reversed", 3, 2, SourceExcerpt{}, true},
		{"past EOF", 10, 10, SourceExcerpt{}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ext.ExtractContext("source.go", tt.start, tt.end, 2)
			if (err != nil) != tt.invalid || got != tt.want {
				t.Fatalf("got %+v, %v; want %+v, invalid=%v", got, err, tt.want, tt.invalid)
			}
		})
	}
}

func TestFileExtractor_ExtractFunction(t *testing.T) {
	dir := t.TempDir()
	filePath := writeTestFile(t, dir)
	ext := NewFileExtractor(dir, DefaultOptions())

	result, err := ext.ExtractFunction(filePath, 8, 10)
	if err != nil {
		t.Fatalf("ExtractFunction failed: %v", err)
	}

	expected := "func main() {\n\t// Read parameters from environment variables\n\tname := os.Getenv(\"NAME\")"
	if result != expected {
		t.Errorf("ExtractFunction result mismatch\nexpected:\n%q\n\ngot:\n%q", expected, result)
	}
}

func TestFileExtractor_ExtractFunction_LastLines(t *testing.T) {
	dir := t.TempDir()
	filePath := writeTestFile(t, dir)
	ext := NewFileExtractor(dir, DefaultOptions())

	result, err := ext.ExtractFunction(filePath, 18, 20)
	if err != nil {
		t.Fatalf("ExtractFunction failed: %v", err)
	}

	expected := "func add(a, b int) int {\n\treturn a + b\n}"
	if result != expected {
		t.Errorf("ExtractFunction result mismatch\nexpected:\n%q\n\ngot:\n%q", expected, result)
	}
}

func TestFileExtractor_ExtractContext(t *testing.T) {
	dir := t.TempDir()
	filePath := writeTestFile(t, dir)
	ext := NewFileExtractor(dir, DefaultOptions())

	result, err := ext.ExtractContext(filePath, 8, 10, 2)
	if err != nil {
		t.Fatalf("ExtractContext failed: %v", err)
	}

	if result.StartLine != 6 || result.EndLine != 12 {
		t.Fatalf("unexpected range: %+v", result)
	}
	expected := ")\n\nfunc main() {\n\t// Read parameters from environment variables\n\tname := os.Getenv(\"NAME\")\n\tif name == \"\" {\n\t\tname = \"World\""
	if result.Content != expected {
		t.Errorf("ExtractContext result mismatch\nexpected:\n%q\n\ngot:\n%q", expected, result.Content)
	}
}

func TestFileExtractor_ExtractContext_DefaultContextLines(t *testing.T) {
	dir := t.TempDir()
	filePath := writeTestFile(t, dir)
	ext := NewFileExtractor(dir, DefaultOptions())

	// contextLines=0 is replaced by default value 5, reading 5 lines above and below line 8 (lines 3-13)
	result, err := ext.ExtractContext(filePath, 8, 8, 0)
	if err != nil {
		t.Fatalf("ExtractContext failed: %v", err)
	}

	if result.StartLine != 3 || result.EndLine != 13 {
		t.Fatalf("unexpected range: %+v", result)
	}
	expected := "import (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() {\n\t// Read parameters from environment variables\n\tname := os.Getenv(\"NAME\")\n\tif name == \"\" {\n\t\tname = \"World\"\n\t}"
	if result.Content != expected {
		t.Errorf("ExtractContext result mismatch\nexpected:\n%q\n\ngot:\n%q", expected, result.Content)
	}
}

func TestFileExtractor_ExtractContext_StartLine(t *testing.T) {
	dir := t.TempDir()
	filePath := writeTestFile(t, dir)
	ext := NewFileExtractor(dir, DefaultOptions())

	result, err := ext.ExtractFunction(filePath, 1, 1)
	if err != nil {
		t.Fatalf("ExtractFunction failed: %v", err)
	}

	expected := "package main"
	if result != expected {
		t.Errorf("want %q, got %q", expected, result)
	}
}

func TestFileExtractor_InvalidLineRange(t *testing.T) {
	dir := t.TempDir()
	filePath := writeTestFile(t, dir)
	ext := NewFileExtractor(dir, DefaultOptions())

	_, err := ext.ExtractFunction(filePath, 10, 5)
	if err == nil {
		t.Fatal("expected error for invalid line range, got none")
	}
}

func TestFileExtractor_StartLineExceedsFile(t *testing.T) {
	dir := t.TempDir()
	filePath := writeTestFile(t, dir)
	ext := NewFileExtractor(dir, DefaultOptions())

	_, err := ext.ExtractFunction(filePath, 100, 110)
	if err == nil {
		t.Fatal("expected error for start line exceeding file, got none")
	}
}

func TestFileExtractor_WithTrimIndent(t *testing.T) {
	source := "\tline1\n\t\tline2\n\tline3"
	dir := t.TempDir()
	filePath := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(filePath, []byte(source), 0644); err != nil {
		t.Fatalf("write test file failed: %v", err)
	}

	opts := ExtractOptions{TrimIndent: true, MaxLines: 200}
	ext := NewFileExtractor(dir, opts)

	result, err := ext.ExtractFunction(filePath, 1, 3)
	if err != nil {
		t.Fatalf("ExtractFunction failed: %v", err)
	}

	expected := "line1\n\tline2\nline3"
	if result != expected {
		t.Errorf("TrimIndent result mismatch\nexpected:\n%q\n\ngot:\n%q", expected, result)
	}
}

func TestFileExtractor_WithMaxLines(t *testing.T) {
	dir := t.TempDir()
	filePath := writeTestFile(t, dir)
	opts := ExtractOptions{MaxLines: 2}
	ext := NewFileExtractor(dir, opts)

	// Read lines 8-11, then apply the exact two-line limit.
	result, err := ext.ExtractFunction(filePath, 8, 11)
	if err != nil {
		t.Fatalf("ExtractFunction failed: %v", err)
	}

	expected := "func main() {\n\t// Read parameters from environment variables"
	if result != expected {
		t.Errorf("MaxLines result mismatch\nexpected:\n%q\n\ngot:\n%q", expected, result)
	}
}

// TestFileExtractorRejectsRootEscape verifies relative and absolute path confinement.
func TestFileExtractorRejectsRootEscape(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.go")
	if err := os.WriteFile(outside, []byte("package outside\n"), 0o600); err != nil {
		t.Fatalf("write outside source: %v", err)
	}
	ext := NewFileExtractor(root, DefaultOptions())
	relative, err := filepath.Rel(root, outside)
	if err != nil {
		t.Fatalf("relative path: %v", err)
	}

	tests := []struct {
		name string
		path string
	}{
		{name: "relative traversal", path: relative},
		{name: "absolute outside root", path: outside},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := ext.ExtractFunction(test.path, 1, 1); err == nil {
				t.Fatal("ExtractFunction() error = nil")
			}
		})
	}
}

// TestFileExtractorRejectsSymlinkEscape verifies resolved links remain under root.
func TestFileExtractorRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.go")
	if err := os.WriteFile(outside, []byte("package outside\n"), 0o600); err != nil {
		t.Fatalf("write outside source: %v", err)
	}
	link := filepath.Join(root, "link.go")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	ext := NewFileExtractor(root, DefaultOptions())
	if _, err := ext.ExtractFunction("link.go", 1, 1); err == nil {
		t.Fatal("ExtractFunction() error = nil")
	}
}

// TestFileExtractorAllowsSymlinkRoot verifies canonical root comparison.
func TestFileExtractorAllowsSymlinkRoot(t *testing.T) {
	actualRoot := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(actualRoot, "main.go"), []byte("package main\n"), 0o600,
	); err != nil {
		t.Fatalf("write source: %v", err)
	}
	linkRoot := filepath.Join(t.TempDir(), "source")
	if err := os.Symlink(actualRoot, linkRoot); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	ext := NewFileExtractor(linkRoot, DefaultOptions())
	content, err := ext.ExtractFunction("main.go", 1, 1)
	if err != nil {
		t.Fatalf("ExtractFunction() error = %v", err)
	}
	if content != "package main" {
		t.Fatalf("ExtractFunction() = %q", content)
	}
}

func TestFileExtractor_RelativePath(t *testing.T) {
	dir := t.TempDir()
	relPath := "main.go"
	fullPath := filepath.Join(dir, relPath)
	if err := os.WriteFile(fullPath, []byte(testSourceCode), 0644); err != nil {
		t.Fatalf("write test file failed: %v", err)
	}

	ext := NewFileExtractor(dir, DefaultOptions())

	result, err := ext.ExtractFunction(relPath, 1, 3)
	if err != nil {
		t.Fatalf("ExtractFunction relative path failed: %v", err)
	}

	expected := "package main\n\nimport ("
	if result != expected {
		t.Errorf("relative path result mismatch\nexpected:\n%q\n\ngot:\n%q", expected, result)
	}
}

func TestFileExtractor_AbsolutePath(t *testing.T) {
	dir := t.TempDir()
	absPath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(absPath, []byte(testSourceCode), 0644); err != nil {
		t.Fatalf("write test file failed: %v", err)
	}

	ext := NewFileExtractor("", DefaultOptions())

	result, err := ext.ExtractFunction(absPath, 1, 1)
	if err != nil {
		t.Fatalf("ExtractFunction absolute path failed: %v", err)
	}

	expected := "package main"
	if result != expected {
		t.Errorf("absolute path result mismatch\nexpected:\n%q\n\ngot:\n%q", expected, result)
	}
}

func TestDefaultOptions(t *testing.T) {
	opts := DefaultOptions()
	if opts.ContextLines != 5 {
		t.Errorf("expected ContextLines=5, got %d", opts.ContextLines)
	}
	if opts.MaxLines != 200 {
		t.Errorf("expected MaxLines=200, got %d", opts.MaxLines)
	}
	if opts.TrimIndent != false {
		t.Errorf("expected TrimIndent=false, got %v", opts.TrimIndent)
	}
}
