package commentstrip

import (
	"strings"
	"testing"
)

func TestStripPythonCommentsAndTripleQuotes(t *testing.T) {
	input := "value = \"# kept\" # removed\ntext = '''# kept\ninside''' # removed\n"

	got := mustStrip(t, input, "python", Options{})
	if !strings.Contains(got, "\"# kept\"") || !strings.Contains(got, "'''# kept\ninside'''") {
		t.Fatalf("Python string literals were changed: %q", got)
	}
	if strings.Contains(got, "removed") {
		t.Fatalf("Python comment text survived: %q", got)
	}
}

func TestStripShellShebangPolicy(t *testing.T) {
	input := "#!/usr/bin/env bash\necho \"# kept\" # removed\n"

	strict := mustStrip(t, input, "shell", Options{})
	if strings.Contains(strict, "#!/usr/bin/env bash") || strings.Contains(strict, "removed") {
		t.Fatalf("strict shell stripping kept a comment: %q", strict)
	}

	kept := mustStrip(t, input, "shell", Options{PreserveDirectives: true})
	if !strings.Contains(kept, "#!/usr/bin/env bash") || strings.Contains(kept, "removed") {
		t.Fatalf("directive policy handled shell comments incorrectly: %q", kept)
	}
}

func TestStripHashStyleStringAndAlias(t *testing.T) {
	input := "url: \"https://example.test/#anchor\" # removed\n"

	got := mustStrip(t, input, "config.yml", Options{})
	if !strings.Contains(got, "https://example.test/#anchor") || strings.Contains(got, "removed") {
		t.Fatalf("YAML alias handling failed: %q", got)
	}
}
