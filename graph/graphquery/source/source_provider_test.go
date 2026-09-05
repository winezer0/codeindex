package source_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/source"
)

func TestFileSourceProviderReadsContextAndHonorsLineLimit(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "main.go")
	require.NoError(t, os.WriteFile(filePath, []byte("one\ntwo\nthree\nfour\nfive\n"), 0o600))
	provider, err := source.NewFileSourceProvider(root, source.FileSourceOptions{ContextLines: 1, MaxLines: 2})
	require.NoError(t, err)
	snippet, err := provider.ReadSpan(context.Background(), graphquery.SourceFile{Path: "main.go"}, graphquery.SourceSpan{
		FilePath: "main.go", StartLine: 3, EndLine: 3,
	})
	require.NoError(t, err)
	require.True(t, snippet.Available)
	require.True(t, snippet.Truncated)
	require.Equal(t, []graphquery.SourceLine{{Number: 2, Text: "two"}, {Number: 3, Text: "three"}}, snippet.Lines)
	require.Equal(t, "two\nthree", snippet.Text)
}
func TestFileSourceProviderRejectsOutsideRootAndInvalidSpans(t *testing.T) {
	root := t.TempDir()
	provider, err := source.NewFileSourceProvider(root)
	require.NoError(t, err)
	_, err = provider.ReadSpan(context.Background(), graphquery.SourceFile{Path: "../outside.go"}, graphquery.SourceSpan{StartLine: 1})
	require.Error(t, err)
	_, err = provider.ReadSpan(context.Background(), graphquery.SourceFile{Path: "main.go"}, graphquery.SourceSpan{StartLine: 0})
	require.Error(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = provider.ReadSpan(ctx, graphquery.SourceFile{Path: "main.go"}, graphquery.SourceSpan{StartLine: 1})
	require.ErrorIs(t, err, context.Canceled)
}
func TestFileSourceProviderReportsMissingFileAndInvalidRoot(t *testing.T) {
	root := t.TempDir()
	provider, err := source.NewFileSourceProvider(root)
	require.NoError(t, err)
	_, err = provider.ReadSpan(context.Background(), graphquery.SourceFile{Path: "missing.go"}, graphquery.SourceSpan{StartLine: 1})
	require.Error(t, err)
	filePath := filepath.Join(root, "not-a-directory")
	require.NoError(t, os.WriteFile(filePath, []byte("file"), 0o600))
	_, err = source.NewFileSourceProvider(filePath)
	require.Error(t, err)
}
func TestFileSourceProviderRejectsSpanOutsideFile(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("one\n"), 0o600))
	provider, err := source.NewFileSourceProvider(root)
	require.NoError(t, err)
	_, err = provider.ReadSpan(context.Background(), graphquery.SourceFile{Path: "main.go"}, graphquery.SourceSpan{StartLine: 5})
	require.Error(t, err)
}
