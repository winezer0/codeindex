package excludes

import (
	"path/filepath"
	"testing"
)

func TestIsTestPathUsesSharedPatterns(t *testing.T) {
	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "go file", path: "pkg/service/service_test.go", want: true},
		{name: "java test directory", path: "src/test/java/app/Service.java", want: true},
		{name: "kotlin suffix", path: "src/app/ServiceTest.kt", want: true},
		{name: "typescript spec", path: "web/src/app.spec.ts", want: true},
		{name: "mock directory", path: "web/src/__mocks__/client.ts", want: true},
		{name: "python prefix", path: "tests/test_service.py", want: true},
		{name: "ruby test", path: "lib/service_test.rb", want: true},
		{name: "generic test directory", path: "internal/test/service.go", want: true},
		{name: "csharp suffix", path: "src/ServiceTests.cs", want: true},
		{name: "php suffix", path: "tests/ServiceTest.php", want: true},
		{name: "testdata directory", path: "pkg/testdata/input.go", want: true},
		{name: "normal source", path: "pkg/service/service.go", want: false},
		{name: "testing prefix is not a test directory", path: "pkg/testing/service.go", want: false},
		{name: "empty path", path: "", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsTestPath(test.path); got != test.want {
				t.Fatalf("IsTestPath(%q) = %v, want %v", test.path, got, test.want)
			}
		})
	}
}

func TestIsTestPathAcceptsAbsolutePaths(t *testing.T) {
	root := t.TempDir()
	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "absolute test file", path: filepath.Join(root, "pkg", "service_test.go"), want: true},
		{name: "absolute test directory", path: filepath.Join(root, "testdata", "input.go"), want: true},
		{name: "absolute normal file", path: filepath.Join(root, "pkg", "service.go"), want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsTestPath(test.path); got != test.want {
				t.Fatalf("IsTestPath(%q) = %v, want %v", test.path, got, test.want)
			}
		})
	}
}
