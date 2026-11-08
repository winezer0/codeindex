package rule

import "testing"

// TestDiscoverySelectors preserves catalog expression semantics and receiver identity boundaries.
func TestDiscoverySelectors(t *testing.T) {
	for _, test := range []struct {
		name, expression, nameValue, qualified string
		match, failure                         bool
	}{
		{name: "empty"},
		{name: "bare", expression: "execve", nameValue: "execve", match: true},
		{name: "catalog_expression", expression: "filepath.Join", qualified: "path/filepath.Join", match: true},
		{name: "glob", expression: "*Handler*", qualified: "app.HTTPHandler.Serve", match: true},
		{name: "regex", expression: `^app\.Read$`, qualified: "app.Read", match: true},
		{name: "receiver", expression: "database/sql.(*DB).Query", qualified: "database/sql.DB.Query", match: true},
		{name: "wrong_receiver", expression: "database/sql.(*DB).Query", qualified: "app.DB.Query"},
		{name: "bare_receiver_method", expression: "database/sql.(*DB).Query", nameValue: "Query"},
		{name: "invalid", expression: "[", failure: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			selector, err := CompileEndpointDiscoverySelector(test.expression)
			if (err != nil) != test.failure || selector.Matches(test.nameValue, test.qualified) != test.match {
				t.Fatalf("match=%v error=%v; want=%v failure=%v", selector.Matches(test.nameValue, test.qualified), err, test.match, test.failure)
			}
		})
	}
}

// TestCompileEndpointSelector covers literal identity, regex, glob and pointer-receiver boundaries.
func TestCompileEndpointSelector(t *testing.T) {
	for _, test := range []struct {
		name, input, symbol, qualified string
		pattern, match                 bool
		failure                        string
	}{
		{name: "empty"},
		{name: "literal", input: "os/exec.Command", symbol: "Command", qualified: "os/exec.Command"},
		{name: "pointer literal", input: "database/sql.(*DB).Query", symbol: "Query"},
		{name: "glob qualified", input: "app.*Handler*", qualified: "app.HTTPHandler.ServeHTTP", pattern: true, match: true},
		{name: "glob name", input: "*Handler*", symbol: "Handler", pattern: true, match: true},
		{name: "glob negative", input: "app.*Handler", qualified: "other.Handler", pattern: true},
		{name: "pointer glob", input: "database/sql.(*DB).Query*", qualified: "database/sql.(*DB).QueryContext", pattern: true, match: true},
		{name: "pointer star literal", input: "database/sql.(*DB).Query*", qualified: "database/sql.(DB).QueryContext", pattern: true},
		{name: "unclosed receiver", input: "app.(*Handler", qualified: "app.(HTTPHandler", pattern: true, match: true},
		{name: "unicode glob", input: "pkg.处理*", qualified: "pkg.处理请求", pattern: true, match: true},
		{name: "regex", input: `^app\.http\..*ServeHTTP$`, qualified: "app.http.ServeHTTP", pattern: true, match: true},
		{name: "regex negative", input: `^app\.http\..*ServeHTTP$`, qualified: "app.tcp.ServeHTTP", pattern: true},
		{name: "regex escape", input: `\d`, symbol: "4", pattern: true, match: true},
		{name: "invalid regex", input: "[", pattern: true, failure: "invalid endpoint regex \"[\": error parsing regexp: missing closing ]: `[`"},
	} {
		t.Run(test.name, func(t *testing.T) {
			selector, pattern, err := CompileEndpointSelector(test.input)
			if test.failure != "" {
				if err == nil || err.Error() != test.failure || pattern != test.pattern {
					t.Fatalf("compile = %v, %v; want %v, %q", pattern, err, test.pattern, test.failure)
				}
				return
			}
			if err != nil || pattern != test.pattern {
				t.Fatalf("compile = %v, %v; want %v, nil", pattern, err, test.pattern)
			}
			if got := selector.Matches(test.symbol, test.qualified); got != test.match {
				t.Fatalf("match = %v, want %v", got, test.match)
			}
		})
	}
}
