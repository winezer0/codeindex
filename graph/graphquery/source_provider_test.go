package graphquery

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFileSourceProviderReadsContextAndHonorsLineLimit(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "main.go")
	require.NoError(t, os.WriteFile(filePath, []byte("one\ntwo\nthree\nfour\nfive\n"), 0o600))
	provider, err := NewFileSourceProvider(root, FileSourceOptions{ContextLines: 1, MaxLines: 2})
	require.NoError(t, err)

	snippet, err := provider.ReadSpan(context.Background(), SourceFile{Path: "main.go"}, SourceSpan{
		FilePath: "main.go", StartLine: 3, EndLine: 3,
	})

	require.NoError(t, err)
	require.True(t, snippet.Available)
	require.True(t, snippet.Truncated)
	require.Equal(t, []SourceLine{{Number: 2, Text: "two"}, {Number: 3, Text: "three"}}, snippet.Lines)
	require.Equal(t, "two\nthree", snippet.Text)
}

func TestFileSourceProviderRejectsOutsideRootAndInvalidSpans(t *testing.T) {
	root := t.TempDir()
	provider, err := NewFileSourceProvider(root)
	require.NoError(t, err)

	_, err = provider.ReadSpan(context.Background(), SourceFile{Path: "../outside.go"}, SourceSpan{StartLine: 1})
	require.Error(t, err)

	_, err = provider.ReadSpan(context.Background(), SourceFile{Path: "main.go"}, SourceSpan{StartLine: 0})
	require.Error(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = provider.ReadSpan(ctx, SourceFile{Path: "main.go"}, SourceSpan{StartLine: 1})
	require.ErrorIs(t, err, context.Canceled)
}

func TestFileSourceProviderReportsMissingFileAndInvalidRoot(t *testing.T) {
	root := t.TempDir()
	provider, err := NewFileSourceProvider(root)
	require.NoError(t, err)

	_, err = provider.ReadSpan(context.Background(), SourceFile{Path: "missing.go"}, SourceSpan{StartLine: 1})
	require.Error(t, err)

	filePath := filepath.Join(root, "not-a-directory")
	require.NoError(t, os.WriteFile(filePath, []byte("file"), 0o600))
	_, err = NewFileSourceProvider(filePath)
	require.Error(t, err)
}

func TestFileSourceProviderRejectsSpanOutsideFile(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("one\n"), 0o600))
	provider, err := NewFileSourceProvider(root)
	require.NoError(t, err)

	_, err = provider.ReadSpan(context.Background(), SourceFile{Path: "main.go"}, SourceSpan{StartLine: 5})
	require.Error(t, err)
}
