package commentstrip

import (
	"errors"
	"testing"
)

func TestStripUnknownLanguage(t *testing.T) {
	_, err := StripComments("x", "unknown-language")
	if !errors.Is(err, ErrUnsupportedLanguage) {
		t.Fatalf("error = %v, want ErrUnsupportedLanguage", err)
	}
}

func TestStripLanguageNormalization(t *testing.T) {
	if _, err := StripComments("// comment\nvalue", "C:\\src\\main.GO"); err != nil {
		t.Fatalf("filename language normalization failed: %v", err)
	}
	if _, err := StripComments("# comment\nvalue", ".PY"); err != nil {
		t.Fatalf("extension language normalization failed: %v", err)
	}
}

func TestStripEmptySource(t *testing.T) {
	got := mustStrip(t, "", "go", Options{})
	if got != "" {
		t.Fatalf("empty source = %q, want empty string", got)
	}
}

func mustStrip(t *testing.T, source, language string, opts Options) string {
	t.Helper()
	result, err := Strip(source, language, opts)
	if err != nil {
		t.Fatalf("Strip(%q) error = %v", language, err)
	}
	return result
}
