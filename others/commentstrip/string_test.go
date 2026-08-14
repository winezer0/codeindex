package commentstrip

import (
	"strings"
	"testing"
)

func TestStripEscapedStringMarkers(t *testing.T) {
	input := "value := \"escaped quote: \\\" // kept\" // removed\nchar := '/' /* removed */\n"

	got := mustStrip(t, input, "go", Options{})
	if !strings.Contains(got, `escaped quote: \" // kept`) || strings.Contains(got, "removed") {
		t.Fatalf("escaped string markers handled incorrectly: %q", got)
	}
}

func TestStripJavaScriptTemplateMarkers(t *testing.T) {
	input := "const value = `template // kept ${\"/* kept */\"}`; // removed\n"

	got := mustStrip(t, input, "javascript", Options{})
	if !strings.Contains(got, "template // kept") || !strings.Contains(got, "/* kept */") || strings.Contains(got, "removed") {
		t.Fatalf("template string markers handled incorrectly: %q", got)
	}
}

func TestStripUnicodeSource(t *testing.T) {
	input := "变量 := \"注释符号 // 仍在字符串中\" // 删除\n"

	got := mustStrip(t, input, "go", Options{})
	if !strings.Contains(got, "注释符号 // 仍在字符串中") || strings.Contains(got, "删除") {
		t.Fatalf("Unicode source handled incorrectly: %q", got)
	}
}
