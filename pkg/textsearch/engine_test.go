package textsearch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

type rejectingSink struct{ err error }

func (sink rejectingSink) Accept(context.Context, Match) error { return sink.err }

func TestExecuteLineModeIsDeterministicAndPerLine(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{"b.go": "hit hit\n", "a.go": "hit\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	engine, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	plan := Plan{Root: root, Patterns: []Pattern{{ID: "p", Expression: "hit", Extensions: []string{".go"}}}, Mode: MatchLine, Emission: EmitPerLine, Budget: Budget{Workers: 2}}
	result, err := engine.Execute(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a.go", "b.go"}
	got := []string{result.Matches[0].FilePath, result.Matches[1].FilePath}
	if !reflect.DeepEqual(got, want) || len(result.Matches) != 2 {
		t.Fatalf("matches = %+v", result.Matches)
	}
}

func TestExecuteRejectsTraversalAndDuplicatePattern(t *testing.T) {
	engine, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	_, err = engine.Execute(context.Background(), Plan{Root: root, Path: "..", Patterns: []Pattern{{ID: "p", Expression: "x"}}})
	if err == nil {
		t.Fatal("traversal error = nil")
	}
	_, err = engine.Execute(context.Background(), Plan{Root: root, Patterns: []Pattern{{ID: "p", Expression: "x"}, {ID: "p", Expression: "y"}}})
	if err == nil {
		t.Fatal("duplicate pattern error = nil")
	}
}

func TestExecuteReportsUTF8ByteColumns(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "unicode.txt"), []byte("你好 secret\r\nx"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Execute(context.Background(), Plan{
		Root: root, Patterns: []Pattern{{ID: "p", Expression: "secret"}},
		Mode: MatchWholeFile, Emission: EmitPerOccurrence,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 || result.Matches[0].StartByte != 7 || result.Matches[0].EndByte != 13 || result.Matches[0].StartLine != 1 || result.Matches[0].EndLine != 1 || result.Matches[0].StartColumn != 8 || result.Matches[0].EndColumn != 14 {
		t.Fatalf("matches = %+v", result.Matches)
	}
}

func TestExecuteReportsUnicodeMatchAtUTF8Boundaries(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "unicode.txt"), []byte("a🚀b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Execute(context.Background(), Plan{
		Root: root, Patterns: []Pattern{{ID: "p", Expression: "🚀"}},
		Mode: MatchWholeFile, Emission: EmitPerOccurrence,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 {
		t.Fatalf("matches = %+v, want one Unicode match", result.Matches)
	}
	match := result.Matches[0]
	if match.StartByte != 1 || match.EndByte != 5 || match.StartLine != 1 || match.EndLine != 1 || match.StartColumn != 2 || match.EndColumn != 6 {
		t.Fatalf("match = %+v, want original byte range [1,5) at 1:2-1:6", match)
	}
}

func TestExecuteNormalizedCRLFKeepsOriginalByteRangesAndPublicPositions(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "unicode.txt"), []byte("你好 secret\r\nx"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Execute(context.Background(), Plan{
		Root: root, Patterns: []Pattern{{ID: "p", Expression: "secret\\nx"}},
		Mode: MatchWholeFile, Emission: EmitPerOccurrence,
		Policy: FilePolicy{NormalizeNewlines: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 {
		t.Fatalf("matches = %+v, want one normalized CRLF match", result.Matches)
	}
	match := result.Matches[0]
	if match.StartByte != 7 || match.EndByte != 16 || match.StartLine != 1 || match.EndLine != 2 || match.StartColumn != 8 || match.EndColumn != 2 {
		t.Fatalf("match = %+v, want original byte range [7,16) at 1:8-2:2", match)
	}
}

func TestExecuteToPropagatesSinkError(t *testing.T) {
	root := t.TempDir()
	for index := range 20 {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("%02d.txt", index)), []byte("hit\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	engine, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := errors.New("sink stopped")
	_, err = engine.ExecuteTo(context.Background(), Plan{
		Root: root, Patterns: []Pattern{{ID: "p", Expression: "hit"}},
		Budget: Budget{Workers: 4},
	}, rejectingSink{err: want})
	if !errors.Is(err, want) {
		t.Fatalf("ExecuteTo() error = %v", err)
	}
}

func TestFrozenFilesHonorTotalByteBudgetWithoutDeclaredSizes(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("hit\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	engine, _ := New(Options{})
	result, err := engine.Execute(context.Background(), Plan{
		Root: root, Files: []SourceFile{{Path: "a.txt"}, {Path: "b.txt"}},
		Patterns: []Pattern{{ID: "p", Expression: "hit"}},
		Budget:   Budget{MaxTotalBytes: 5}, Mode: MatchLine, Emission: EmitPerLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 || !result.Diagnostics.Truncated || !reflect.DeepEqual(result.Diagnostics.Reasons, []string{"max_total_bytes"}) {
		t.Fatalf("result = %+v", result)
	}
}

func TestWholeFileReportsOnlyTruncatedPatterns(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.txt"), []byte("hit hit once\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine, _ := New(Options{})
	result, err := engine.Execute(context.Background(), Plan{
		Root: root, Patterns: []Pattern{{ID: "many", Expression: "hit"}, {ID: "one", Expression: "once"}},
		Budget: Budget{MaxMatchesPerPattern: 1, MaxMatchesPerFile: 10, MaxMatches: 10},
		Mode:   MatchWholeFile, Emission: EmitPerOccurrence, Errors: ErrorPartial,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Diagnostics.Issues) != 1 || !reflect.DeepEqual(result.Diagnostics.Issues[0].PatternIDs, []string{"many"}) {
		t.Fatalf("diagnostics = %+v", result.Diagnostics)
	}
}

func TestLineModeSupportsLinesUpToFileBudget(t *testing.T) {
	root := t.TempDir()
	content := strings.Repeat("x", 4<<20) + "needle"
	if err := os.WriteFile(filepath.Join(root, "long.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	engine, _ := New(Options{})
	result, err := engine.Execute(context.Background(), Plan{
		Root: root, Patterns: []Pattern{{ID: "p", Expression: "needle"}},
		Budget: Budget{MaxFileBytes: 5 << 20}, Mode: MatchLine, Emission: EmitPerLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 {
		t.Fatalf("matches = %d", len(result.Matches))
	}
}

func TestFrozenInventoryHonorsSkipSymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "target.txt"), []byte("hit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "target.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	engine, _ := New(Options{})
	result, err := engine.Execute(context.Background(), Plan{
		Root: root, Files: []SourceFile{{Path: "link.txt"}}, Patterns: []Pattern{{ID: "p", Expression: "hit"}},
		Policy: FilePolicy{SkipSymlinks: true}, Mode: MatchLine, Emission: EmitPerLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 0 || result.Diagnostics.SkippedFiles != 1 {
		t.Fatalf("result = %+v", result)
	}
}

func TestPatternCheckBudgetStopsBeforeReadingNextFile(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("hit\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	engine, _ := New(Options{})
	result, err := engine.Execute(context.Background(), Plan{
		Root: root, Patterns: []Pattern{{ID: "one", Expression: "hit"}, {ID: "two", Expression: "never"}},
		Budget: Budget{MaxPatternChecks: 2}, Mode: MatchLine, Emission: EmitPerLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Diagnostics.PatternChecks != 2 || !result.Diagnostics.Truncated || !reflect.DeepEqual(result.Diagnostics.Reasons, []string{"max_pattern_checks"}) {
		t.Fatalf("diagnostics = %+v", result.Diagnostics)
	}
}

func TestScanFileRejectsGrowthFromKnownEmptyFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "growing.txt")
	if err := os.WriteFile(path, []byte("now populated"), 0o600); err != nil {
		t.Fatal(err)
	}
	pattern := compiledPattern{source: Pattern{ID: "p", Expression: "populated"}, re: regexp.MustCompile("populated")}
	result := scanFile(context.Background(), Plan{
		Budget: Budget{MaxFileBytes: 1024, MaxTotalBytes: 1},
		Mode:   MatchLine, Emission: EmitPerLine, Errors: ErrorPartial,
	}, newPatternRouter([]compiledPattern{pattern}), sourceFile{
		absolute: path, relative: "growing.txt", size: 0, sizeKnown: true,
	}, 0)
	if result.err != nil || result.diagnostics.FailedFiles != 1 || len(result.matches) != 0 {
		t.Fatalf("scan result = %+v", result)
	}
}
