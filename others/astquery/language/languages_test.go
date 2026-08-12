package language

import "testing"

func TestDefaultResolverSupportsKnownAndUnknownLanguages(t *testing.T) {
	for _, name := range []string{"go", "python", "typescript", "tsx", "c++", "shell"} {
		if DefaultResolver(name) == nil {
			t.Fatalf("language %q was not resolved", name)
		}
	}
	if DefaultResolver("unknown-language") != nil {
		t.Fatal("unknown language unexpectedly resolved")
	}
}
