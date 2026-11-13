package textsearch

import "context"

// Discover freezes the bounded source selection using the same policy as Execute.
func (e *Engine) Discover(ctx context.Context, input Plan) ([]SourceFile, Diagnostics, error) {
	patterns, normalized, err := e.normalize(input)
	if err != nil {
		return nil, Diagnostics{}, err
	}
	files, diagnostics, err := discoverFiles(ctx, normalized, patterns)
	result := make([]SourceFile, 0, len(files))
	for _, file := range files {
		result = append(result, SourceFile{Path: file.relative, Size: file.size, Digest: file.digest})
	}
	return result, diagnostics, err
}
