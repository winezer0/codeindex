package excludes

import "testing"

// TestTestPatternsMatchCommonTestSources verifies the opt-in test policy across supported ecosystems.
func TestTestPatternsMatchCommonTestSources(t *testing.T) {
	t.Parallel()
	matcher := NewMatcher(TestPatterns)
	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "go test", path: "pkg/service/service_test.go", want: true},
		{name: "java test", path: "src/test/java/app/ServiceTest.java", want: true},
		{name: "typescript test", path: "web/src/app.test.ts", want: true},
		{name: "python prefix test", path: "tests/test_service.py", want: true},
		{name: "python suffix test", path: "app/service_test.py", want: true},
		{name: "rust test", path: "src/service_test.rs", want: true},
		{name: "test data", path: "pkg/testdata/input.go", want: true},
		{name: "business source", path: "pkg/service/service.go", want: false},
		{name: "coverage business directory", path: "coverage/service.go", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := matcher.MatchRel(test.path); got != test.want {
				t.Fatalf("MatchRel(%q) = %v, want %v", test.path, got, test.want)
			}
		})
	}
}

// TestBuiltinDoesNotContainTestPatterns verifies tests remain an opt-in exclusion policy.
func TestBuiltinDoesNotContainTestPatterns(t *testing.T) {
	t.Parallel()
	matcher := NewMatcher(BuiltinPatterns())
	for _, path := range []string{
		"pkg/service_test.go",
		"tests/test_service.py",
		"web/src/app.test.ts",
	} {
		if matcher.MatchRel(path) {
			t.Fatalf("Builtin unexpectedly excludes test source %q", path)
		}
	}
}

// TestBuiltinMatchesCacheDirectories verifies cache and agent state directories are always excluded.
func TestBuiltinMatchesCacheDirectories(t *testing.T) {
	t.Parallel()
	matcher := NewMatcher(BuiltinPatterns())
	for _, path := range []string{
		".tmp/result.json",
		".gocache/build/file",
		".cache/tool/data",
		".pytest_cache/state",
		".ruff_cache/state",
		".gradle/cache/file",
		".turbo/cache/file",
		".codegraph/index.db",
		".omo/session.json",
		"mcp.json",
		"config/services.mcp.json",
		"config/claude_desktop_config.json",
	} {
		if !matcher.MatchRel(path) {
			t.Fatalf("Builtin does not exclude cache path %q", path)
		}
	}
}

// TestBuiltinPatternsReturnsIsolatedCopy verifies callers cannot mutate the global policies.
func TestBuiltinPatternsReturnsIsolatedCopy(t *testing.T) {
	t.Parallel()
	first := BuiltinPatterns()
	second := BuiltinPatterns()
	if len(first) == 0 || len(second) == 0 {
		t.Fatal("BuiltinPatterns returned no patterns")
	}
	first[0] = "changed"
	if second[0] == "changed" {
		t.Fatal("BuiltinPatterns returned shared mutable storage")
	}
}
