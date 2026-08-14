package commentstrip

import (
	"strings"
	"testing"
)

func TestStripCStyleComments(t *testing.T) {
	input := "package main\n// removed\nvar a = \"// kept\" /* removed */ + 1\nvar slash = '/' // removed\n/* multi\nline */\nvar b = `/* kept */`\n"

	got := mustStrip(t, input, "go", Options{})
	if !strings.Contains(got, "var a = \"// kept\"") || !strings.Contains(got, "var slash = '/'") || !strings.Contains(got, "var b = `/* kept */`") {
		t.Fatalf("string literals were changed: %q", got)
	}
	if strings.Contains(got, "removed") || strings.Contains(got, "multi") || strings.Contains(got, "line */") {
		t.Fatalf("comment text survived: %q", got)
	}
}

func TestStripPHPComments(t *testing.T) {
	input := "<?php\n$url = \"https://example.test\"; # removed\n/* block */\necho '// kept'; // removed\n"

	got := mustStrip(t, input, "php", Options{})
	if !strings.Contains(got, "https://example.test") || !strings.Contains(got, "'// kept'") {
		t.Fatalf("PHP string literals were changed: %q", got)
	}
	if strings.Contains(got, "removed") || strings.Contains(got, "block") {
		t.Fatalf("PHP comment text survived: %q", got)
	}
}

func TestStripCStyleCommentsPreservesCRLF(t *testing.T) {
	input := "x := 1 // comment\r\n/* block\r\ncontinued */\r\ny := 2\r\n"

	got := mustStrip(t, input, "go", Options{})
	if strings.Count(got, "\r\n") != strings.Count(input, "\r\n") {
		t.Fatalf("CRLF count changed: got %d, want %d", strings.Count(got, "\r\n"), strings.Count(input, "\r\n"))
	}
	if !strings.Contains(got, "y := 2") || strings.Contains(got, "comment") || strings.Contains(got, "continued") {
		t.Fatalf("CRLF source was not stripped correctly: %q", got)
	}
}

func TestStripRustLifetime(t *testing.T) {
	input := "fn value<'a>(input: &'a str) -> &'a str { // removed\n    input\n}\n"

	got := mustStrip(t, input, "rust", Options{})
	if !strings.Contains(got, "fn value<'a>(input: &'a str)") || strings.Contains(got, "removed") {
		t.Fatalf("Rust lifetime or comment handled incorrectly: %q", got)
	}
}

func TestStripUnterminatedBlockComment(t *testing.T) {
	input := "value /* unfinished\nstill comment"

	got := mustStrip(t, input, "c", Options{})
	if !strings.Contains(got, "value") || strings.Contains(got, "unfinished") || strings.Contains(got, "still") {
		t.Fatalf("unterminated block comment was not masked: %q", got)
	}
}
