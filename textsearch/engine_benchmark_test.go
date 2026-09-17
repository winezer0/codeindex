package textsearch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkExecuteMultiPattern(b *testing.B) {
	root := b.TempDir()
	content := strings.Repeat("const password = \"secret\"\n", 200)
	for index := range 100 {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("file-%03d.go", index)), []byte(content), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	patterns := make([]Pattern, 64)
	for index := range patterns {
		expression := fmt.Sprintf("never-%d", index)
		if index == 0 {
			expression = "secret"
		}
		patterns[index] = Pattern{ID: fmt.Sprintf("%03d", index), Expression: expression, Extensions: []string{".go"}}
	}
	engine, err := New(Options{})
	if err != nil {
		b.Fatal(err)
	}
	plan := Plan{
		Root: root, Patterns: patterns, Mode: MatchWholeFile, Emission: EmitPerOccurrence,
		Budget: Budget{MaxFiles: 1000, MaxFileBytes: 1 << 20, MaxMatches: 2_000_000, MaxMatchesPerFile: 20_000, MaxMatchesPerPattern: 20_000, Workers: 8},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := engine.Execute(context.Background(), plan); err != nil {
			b.Fatal(err)
		}
	}
}
