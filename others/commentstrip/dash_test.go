package commentstrip

import (
	"strings"
	"testing"
)

func TestStripSQLComments(t *testing.T) {
	input := "select '-- kept' as value -- removed\n/* block */ select 1\n"

	got := mustStrip(t, input, "sql", Options{})
	if !strings.Contains(got, "'-- kept'") || !strings.Contains(got, "select 1") {
		t.Fatalf("SQL code or string was changed: %q", got)
	}
	if strings.Contains(got, "removed") || strings.Contains(got, "block") {
		t.Fatalf("SQL comment text survived: %q", got)
	}
}

func TestStripLuaLongBlockComment(t *testing.T) {
	input := "local x = 1 --[=[ block comment ]=] local y = 2 -- tail\n"

	got := mustStrip(t, input, "lua", Options{})
	if !strings.Contains(got, "local x = 1") || !strings.Contains(got, "local y = 2") {
		t.Fatalf("Lua code was changed: %q", got)
	}
	if strings.Contains(got, "block comment") || strings.Contains(got, "tail") {
		t.Fatalf("Lua comment text survived: %q", got)
	}
}

func TestStripLuaLongString(t *testing.T) {
	input := "local text = [[contains -- and // markers]] -- removed\n"

	got := mustStrip(t, input, "lua", Options{})
	if !strings.Contains(got, "contains -- and // markers") || strings.Contains(got, "removed") {
		t.Fatalf("Lua long string or comment handled incorrectly: %q", got)
	}
}

func TestStripHaskellNestedComments(t *testing.T) {
	input := "x {- outer {- inner -} outer -} y -- tail\n"

	got := mustStrip(t, input, "haskell", Options{})
	if !strings.Contains(got, "x") || !strings.Contains(got, "y") || strings.Contains(got, "outer") || strings.Contains(got, "tail") {
		t.Fatalf("nested comments were not removed correctly: %q", got)
	}
}
