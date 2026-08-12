// Package rules contains the built-in AST security and code-quality rules。
package sast

import (
	"strings"

	"github.com/winezer0/parser/prequery"
)

//
//

// UnsafePatternDetectors lists rules exposed by the unsafe-pattern analysis。

// 1. error-not-wrapped (Go) -------------------------------------------------
//
// 鍖归厤 `if err != nil { return err }`锛堟垨浠讳綍鍗曞弬鏁扮洿閫氳繑鍥烇級
func detectorErrorNotWrapped() *Detector {
	return &Detector{
		Name:        "error-not-wrapped",
		Description: "Returning a Go error verbatim from `if err != nil` instead of wrapping with `fmt.Errorf(\"鈥? %w\", err)` 鈥?strips the call-site context that makes errors debuggable.",
		Severity:    "warning",
		Languages: map[string]string{
			"go": `
((if_statement
   condition: (binary_expression
     left: (identifier) @errvar
     operator: "!="
     right: (nil))
   consequence: (block
     (statement_list
       (return_statement
         (expression_list
           (identifier) @retvar))))) @match
 (#eq? @errvar @retvar))
`,
		},
	}
}

// 2. sql-string-concat (Go / Python / JS / TS / Ruby) -----------------------
func detectorSQLStringConcat() *Detector {
	return &Detector{
		Name:        "sql-string-concat",
		Description: "SQL-shaped database call whose query argument is built with string concatenation 鈥?strong indicator of SQL injection in any language.",
		Severity:    "error",
		Languages: map[string]string{
			"go": `
((call_expression
   function: (selector_expression
     field: (field_identifier) @fn)
   arguments: (argument_list
     (binary_expression operator: "+") @concat)) @match
 (#match? @fn "^(Query|QueryRow|Exec|QueryContext|ExecContext|QueryRowContext|Prepare|PrepareContext|Raw)$"))
`,
			"python": `
((call
   function: (attribute
     attribute: (identifier) @fn)
   arguments: (argument_list
     (binary_operator operator: "+") @concat)) @match
 (#match? @fn "^(execute|executemany|raw|fetch|fetchall|fetchone)$"))
`,
			"javascript": `
((call_expression
   function: (member_expression
     property: (property_identifier) @fn)
   arguments: (arguments
     (binary_expression operator: "+") @concat)) @match
 (#match? @fn "^(query|execute|exec|run|raw)$"))
`,
			"typescript": `
((call_expression
   function: (member_expression
     property: (property_identifier) @fn)
   arguments: (arguments
     (binary_expression operator: "+") @concat)) @match
 (#match? @fn "^(query|execute|exec|run|raw)$"))
`,
			"ruby": `
((call
   method: (identifier) @fn
   arguments: (argument_list
     (binary operator: "+") @concat)) @match
 (#match? @fn "^(execute|exec_query|find_by_sql|where|select_all)$"))
`,
		},
	}
}

// 3. weak-crypto (Go / Python) ---------------------------------------------
func detectorWeakCrypto() *Detector {
	return &Detector{
		Name:        "weak-crypto",
		Description: "Use of MD5 / SHA-1 / DES / RC4 鈥?cryptographically broken for any security-sensitive purpose. Use SHA-256+, AES-GCM, or ChaCha20-Poly1305 instead.",
		Severity:    "error",
		Languages: map[string]string{
			"go": `
((call_expression
   function: (selector_expression
     operand: (identifier) @pkg
     field: (field_identifier) @fn)) @match
 (#match? @pkg "^(md5|sha1|des|rc4)$")
 (#match? @fn "^(New|Sum|Sum256|NewCipher|NewTripleDESCipher)$"))
`,
			"python": `
((call
   function: (attribute
     object: (identifier) @lib
     attribute: (identifier) @fn)) @match
 (#eq? @lib "hashlib")
 (#match? @fn "^(md5|sha1|new)$"))
`,
		},
	}
}

// 4. panic-in-library (Go) -------------------------------------------------
func detectorPanicInLibrary() *Detector {
	return &Detector{
		Name:        "panic-in-library",
		Description: "`panic(...)` call in non-test Go source. Library code should propagate errors; reserve panic for genuinely unreachable invariants.",
		Severity:    "warning",
		Languages: map[string]string{
			"go": `
((call_expression
   function: (identifier) @fn) @match
 (#eq? @fn "panic"))
`,
		},
		ExcludeTests: true,
	}
}

// 5. goroutine-without-recover (Go) ----------------------------------------
func detectorGoroutineWithoutRecover() *Detector {
	return &Detector{
		Name:        "goroutine-without-recover",
		Description: "`go func(registry *Registry) { 鈥?}()` whose body never calls `recover()` 鈥?a panic anywhere in that goroutine crashes the whole process.",
		Severity:    "warning",
		Languages: map[string]string{
			"go": `
(go_statement
  (call_expression
    function: (func_literal
      body: (block) @body))) @match
`,
		},
		PostFilter: func(qr prequery.QueryResult, _ []byte) bool {
			body, ok := qr.Captures["body"]
			if !ok {
				return false
			}
			// (recover() inside a string literal would suppress
			// the warning) are acceptable here; false positives
			// would erode trust.
			return !strings.Contains(body.Text, "recover()")
		},
	}
}

// 6. http-client-no-timeout (Go) -------------------------------------------
func detectorHTTPClientNoTimeout() *Detector {
	return &Detector{
		Name:        "http-client-no-timeout",
		Description: "`http.Client{}` literal without a `Timeout` field 鈥?defaults to no timeout, which lets a slow upstream wedge the goroutine indefinitely.",
		Severity:    "warning",
		Languages: map[string]string{
			"go": `
((composite_literal
   type: (qualified_type
     package: (package_identifier) @pkg
     name: (type_identifier) @typ)
   body: (literal_value) @body) @match
 (#eq? @pkg "http")
 (#eq? @typ "Client"))
`,
		},
		PostFilter: func(qr prequery.QueryResult, _ []byte) bool {
			body, ok := qr.Captures["body"]
			if !ok {
				return false
			}
			return !strings.Contains(body.Text, "Timeout")
		},
	}
}

// 7. hardcoded-secret (Go / Python / JS / TS / Ruby) ------------------------
func detectorHardcodedSecret() *Detector {
	// APIKey, and api_key all match.
	const cred = "(?i)^(password|passwd|secret|api_?key|token|aws_?secret(_?key)?|access_?key|private_?key)$"
	return &Detector{
		Name:        "hardcoded-secret",
		Description: "Variable named like a credential (`password`, `secret`, `api_key`, `token`, 鈥? assigned a non-trivial string literal. Move to env vars or a secret manager.",
		Severity:    "error",
		Languages: map[string]string{
			"go": `
((short_var_declaration
   left: (expression_list (identifier) @name)
   right: (expression_list (interpreted_string_literal) @val)) @match
 (#match? @name "` + cred + `"))
`,
			"python": `
((assignment
   left: (identifier) @name
   right: (string) @val) @match
 (#match? @name "` + cred + `"))
`,
			"javascript": `
((variable_declarator
   name: (identifier) @name
   value: (string) @val) @match
 (#match? @name "` + cred + `"))
`,
			"typescript": `
((variable_declarator
   name: (identifier) @name
   value: (string) @val) @match
 (#match? @name "` + cred + `"))
`,
			"ruby": `
((assignment
   left: (identifier) @name
   right: (string) @val) @match
 (#match? @name "` + cred + `"))
`,
		},
		PostFilter: func(qr prequery.QueryResult, _ []byte) bool {
			val, ok := qr.Captures["val"]
			if !ok {
				return false
			}
			text := strings.Trim(val.Text, "\"'`")
			if len(text) < 12 {
				return false
			}
			// Reject obvious placeholders.
			lower := strings.ToLower(text)
			for _, marker := range []string{"todo", "fixme", "changeme", "placeholder", "example", "your-", "xxx"} {
				if strings.Contains(lower, marker) {
					return false
				}
			}
			return true
		},
	}
}

// 8. empty-catch (Java / JavaScript / TypeScript / Python) -----------------
func detectorEmptyCatch() *Detector {
	return &Detector{
		Name:        "empty-catch",
		Description: "Catch / except clause with an empty body 鈥?silently swallowing exceptions hides production bugs and breaks observability.",
		Severity:    "warning",
		Languages: map[string]string{
			"java": `
((catch_clause body: (block) @body) @match)
`,
			"javascript": `
((catch_clause body: (statement_block) @body) @match)
`,
			"typescript": `
((catch_clause body: (statement_block) @body) @match)
`,
			"python": `
((except_clause (block) @body) @match)
`,
		},
		PostFilter: func(qr prequery.QueryResult, _ []byte) bool {
			body, ok := qr.Captures["body"]
			if !ok {
				return false
			}
			text := strings.TrimSpace(body.Text)
			text = strings.TrimPrefix(text, "{")
			text = strings.TrimSuffix(text, "}")
			text = strings.TrimSpace(text)
			// comment-only.
			lines := strings.Split(text, "\n")
			meaningful := 0
			for _, ln := range lines {
				s := strings.TrimSpace(ln)
				if s == "" || s == "pass" || s == "..." {
					continue
				}
				if strings.HasPrefix(s, "//") || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "*") {
					continue
				}
				meaningful++
			}
			return meaningful == 0
		},
	}
}

// 9. java-string-equality (Java) -------------------------------------------
func detectorJavaStringEquality() *Detector {
	return &Detector{
		Name:        "java-string-equality",
		Description: "Java string comparison via `==` (compares object identity, not content). Use `.equals()` or `Objects.equals()`.",
		Severity:    "warning",
		Languages: map[string]string{
			"java": `
[
  ((binary_expression
     left: (identifier)
     operator: "=="
     right: (string_literal)) @match)
  ((binary_expression
     left: (string_literal)
     operator: "=="
     right: (identifier)) @match)
]
`,
		},
	}
}

// 10. python-mutable-default-arg (Python) -----------------------------------
func detectorPythonMutableDefault() *Detector {
	return &Detector{
		Name:        "python-mutable-default-arg",
		Description: "Python function default value is a mutable container (list / dict / set). The container is created once at def time and shared across every call 鈥?almost certainly a bug.",
		Severity:    "warning",
		Languages: map[string]string{
			"python": `
((default_parameter
   value: [(list) (dictionary) (set)]) @match)
`,
		},
	}
}

// 11. unsafe-rust-unwrap (Rust) ---------------------------------------------
func detectorRustUnwrap() *Detector {
	return &Detector{
		Name:        "unsafe-rust-unwrap",
		Description: "Rust `.unwrap()` / `.expect()` / `.unwrap_or_else()` / `.unwrap_err()` / `.expect_err()` in non-test source 鈥?panics on the failure path. Propagate with `?` or handle the `None` / `Err` branch explicitly.",
		Severity:    "warning",
		Languages: map[string]string{
			"rust": `
((call_expression
   function: (field_expression
     field: (field_identifier) @method)) @match
 (#match? @method "^(unwrap|expect|unwrap_or_else|unwrap_err|expect_err)$"))
`,
		},
		ExcludeTests: true,
	}
}

// 12. unsafe-rust-panic-macro (Rust) ----------------------------------------
func detectorRustPanicMacro() *Detector {
	return &Detector{
		Name:        "unsafe-rust-panic-macro",
		Description: "Rust `panic!` / `todo!` / `unimplemented!` / `unreachable!` macro invocation outside tests. `todo!` and `unimplemented!` mark incomplete code paths; `panic!` aborts the process on hit.",
		Severity:    "warning",
		Languages: map[string]string{
			"rust": `
((macro_invocation
   macro: (identifier) @name) @match
 (#match? @name "^(panic|todo|unimplemented|unreachable)$"))
`,
		},
		ExcludeTests: true,
	}
}

// 13. unsafe-rust-assert-macro (Rust) ---------------------------------------
//
// `assert!`, `assert_eq!`, `assert_ne!`, `debug_assert!`,
func detectorRustAssertMacro() *Detector {
	return &Detector{
		Name:        "unsafe-rust-assert-macro",
		Description: "Rust `assert!` / `assert_eq!` / `assert_ne!` (and `debug_assert*` variants) outside tests. Plain `assert!` panics in release; `debug_assert!` is silently compiled out 鈥?both are usually a sign that an invariant should be a proper `Result` / typed error instead.",
		Severity:    "info",
		Languages: map[string]string{
			"rust": `
((macro_invocation
   macro: (identifier) @name) @match
 (#match? @name "^(assert|assert_eq|assert_ne|debug_assert|debug_assert_eq|debug_assert_ne)$"))
`,
		},
		ExcludeTests: true,
	}
}

// 14. unsafe-rust-block (Rust) ----------------------------------------------
func detectorRustUnsafeBlock() *Detector {
	return &Detector{
		Name:        "unsafe-rust-block",
		Description: "Rust `unsafe { 鈥?}` block or `unsafe fn` declaration. Every `unsafe` site is a hand-audit boundary 鈥?soundness obligations cannot be checked by the compiler.",
		Severity:    "warning",
		Languages: map[string]string{
			"rust": `
[
  (unsafe_block) @match
  ((function_item
     (function_modifiers) @mods) @match
   (#match? @mods "unsafe"))
]
`,
		},
		ExcludeTests: true,
	}
}

// 15. unsafe-python-assert (Python) -----------------------------------------
func detectorPythonAssert() *Detector {
	return &Detector{
		Name:        "unsafe-python-assert",
		Description: "Python `assert` statement in non-test source. The `-O` / `PYTHONOPTIMIZE` flag strips every assert at bytecode-compile time, so production invariants guarded by assert silently disappear. Use `if not cond: raise <ConcreteError>` instead.",
		Severity:    "warning",
		Languages: map[string]string{
			"python": `
(assert_statement) @match
`,
		},
		ExcludeTests: true,
	}
}

// 16. unsafe-js-throw (JavaScript / TypeScript) -----------------------------
func detectorJSThrowInProd() *Detector {
	return &Detector{
		Name:        "unsafe-js-throw",
		Description: "JavaScript / TypeScript `throw` statement in non-test source. Throwing inside async / Promise chains skips every synchronous handler; throwing non-Error values breaks consumers relying on `.message` / `.stack`. Review every site.",
		Severity:    "info",
		Languages: map[string]string{
			"javascript": `
(throw_statement) @match
`,
			"typescript": `
(throw_statement) @match
`,
		},
		ExcludeTests: true,
	}
}
