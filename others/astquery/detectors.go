package astquery

import (
	"strings"

	"github.com/winezer0/parser/prequery"
)

// 捆绑的探测器列表。每条规则：
//   - 具有稳定的 kebab-case 名称（代理可见的句柄）。
//   - 设置 `match` 作为行的锚点捕获，以便 engine.pickAnchor
//     落在有意义的跨度上，而不是整个子树。
//   - 默认 ExcludeTests=true，以便测试夹具不会淹没
//     真实的发现；少数也应该标记测试的规则选择退出。
//
// 模式风格：当谓词应用于整个规则时，每个模式都包裹在 `((…) @match (#…?))` 中。
// 捕获名称是规则中记录的简短小写标识符。
//
// 添加探测器：编写模式，从 init() 注册它，
// 在 detectors_test.go 中添加 golden 测试。保持数量紧凑 —
// 十个高信号规则比五十个嘈杂的规则更经久耐用。

func init() {
	RegisterDetector(detectorErrorNotWrapped())
	RegisterDetector(detectorSQLStringConcat())
	RegisterDetector(detectorWeakCrypto())
	RegisterDetector(detectorPanicInLibrary())
	RegisterDetector(detectorGoroutineWithoutRecover())
	RegisterDetector(detectorHTTPClientNoTimeout())
	RegisterDetector(detectorHardcodedSecret())
	RegisterDetector(detectorEmptyCatch())
	RegisterDetector(detectorJavaStringEquality())
	RegisterDetector(detectorPythonMutableDefault())
	RegisterDetector(detectorRustUnwrap())
	RegisterDetector(detectorRustPanicMacro())
	RegisterDetector(detectorRustAssertMacro())
	RegisterDetector(detectorRustUnsafeBlock())
	RegisterDetector(detectorPythonAssert())
	RegisterDetector(detectorJSThrowInProd())
}

// UnsafePatternDetectors 列出由 `analyze kind=unsafe_patterns` 捆绑的探测器名称。
// 该集合是权威的 — `handleAnalyzeUnsafePatterns` 遍历此切片以分发引擎。
// 将列表放在这里（在注册旁边）意味着一次编辑即可将规则添加到捆绑包和 search_ast 表面。
var UnsafePatternDetectors = []string{
	// Go — already in the panic-in-library detector.
	"panic-in-library",
	// Rust.
	"unsafe-rust-unwrap",
	"unsafe-rust-panic-macro",
	"unsafe-rust-assert-macro",
	"unsafe-rust-block",
	// Python.
	"unsafe-python-assert",
	// JavaScript / TypeScript.
	"unsafe-js-throw",
}

// 1. error-not-wrapped (Go) -------------------------------------------------
//
// 匹配 `if err != nil { return err }`（或任何单参数直通返回）
// 而没有 `fmt.Errorf(..., %w, err)` 包装。
// 从条件中捕获 @errvar，从返回中捕获 @retvar，
// 然后断言它们相同，以免在无关的错误处理上产生误报。
func detectorErrorNotWrapped() *Detector {
	return &Detector{
		Name:        "error-not-wrapped",
		Description: "Returning a Go error verbatim from `if err != nil` instead of wrapping with `fmt.Errorf(\"…: %w\", err)` — strips the call-site context that makes errors debuggable.",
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
//
// 标记通过字符串拼接构建查询的 SQL 形调用点。
// 探测器是保守的 — 它仅在已知的方法名（`Query`、`Exec`、`execute`、`query`、
// `find_by_sql`）上触发，因此字符串上的泛型 `+` 不会充斥审计。
// 定义上跨语言。
func detectorSQLStringConcat() *Detector {
	return &Detector{
		Name:        "sql-string-concat",
		Description: "SQL-shaped database call whose query argument is built with string concatenation — strong indicator of SQL injection in any language.",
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
//
// 标记已知加密较弱的哈希或对称密码构造器：MD5、SHA-1、DES、RC4。
// 无论用于密码哈希还是 HMAC 密钥，这些都已弃用；
// 唯一的合法用途是对非安全相关数据进行校验和。
func detectorWeakCrypto() *Detector {
	return &Detector{
		Name:        "weak-crypto",
		Description: "Use of MD5 / SHA-1 / DES / RC4 — cryptographically broken for any security-sensitive purpose. Use SHA-256+, AES-GCM, or ChaCha20-Poly1305 instead.",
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
//
// 直接的 `panic(...)` 调用。自动排除 `_test.go`；
// 在测试中 panic 是正确的原语。在库/生产代码中，
// panic 应保留给"不可达"的不变量 — 返回错误替代。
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
//
// 一个 `go func() { … }()`，其主体从未调用 `recover()`。
// goroutine 主体内的 panic 会使进程崩溃；规范的修复方法是在 goroutine 顶部
// 使用 `defer func() { _ = recover() }()`。
// 纯 AST 谓词无法表达节点的"缺失"，因此后置过滤器读取主体文本并查找 recover 调用。
func detectorGoroutineWithoutRecover() *Detector {
	return &Detector{
		Name:        "goroutine-without-recover",
		Description: "`go func() { … }()` whose body never calls `recover()` — a panic anywhere in that goroutine crashes the whole process.",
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
			// Conservative containment check — false negatives
			// (recover() inside a string literal would suppress
			// the warning) are acceptable here; false positives
			// would erode trust.
			return !strings.Contains(body.Text, "recover()")
		},
	}
}

// 6. http-client-no-timeout (Go) -------------------------------------------
//
// 未设置 `Timeout` 的 `&http.Client{}` 或 `http.Client{}` 字面量。
// 默认零值超时意味着永远不响应的上游将永久阻塞 goroutine —
// 一个经典的生产级中断触发器。
func detectorHTTPClientNoTimeout() *Detector {
	return &Detector{
		Name:        "http-client-no-timeout",
		Description: "`http.Client{}` literal without a `Timeout` field — defaults to no timeout, which lets a slow upstream wedge the goroutine indefinitely.",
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
//
// 任何左侧标识符名称看起来像凭据（password / secret / api_key / apiKey / token）
// 且右侧是有意义长度的字符串字面量的赋值。
// 后置过滤器拒绝占位符字符串（长度 < 12，或纯标点符号），
// 因此探测器不会充斥每个 `password = ""` 空默认值。
func detectorHardcodedSecret() *Detector {
	// (?i) makes the regex case-insensitive so apiKey, ApiKey,
	// APIKey, and api_key all match.
	const cred = "(?i)^(password|passwd|secret|api_?key|token|aws_?secret(_?key)?|access_?key|private_?key)$"
	return &Detector{
		Name:        "hardcoded-secret",
		Description: "Variable named like a credential (`password`, `secret`, `api_key`, `token`, …) assigned a non-trivial string literal. Move to env vars or a secret manager.",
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
//
// 一个主体为空（或在 Python 中只有 `pass`）的 try/except|catch。
// 静默吞没异常是一个近乎通用的错误模式 — 我们希望至少有一个日志调用
// 或解释原因的注释。
func detectorEmptyCatch() *Detector {
	return &Detector{
		Name:        "empty-catch",
		Description: "Catch / except clause with an empty body — silently swallowing exceptions hides production bugs and breaks observability.",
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
			// Strip trivial bodies — empty, pass, ellipsis,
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
//
// `s == "foo"` 或 `"foo" == s` — Java 通过 `==` 比较字符串
// 比较的是对象标识，而不是内容。这个臭名昭著的错误在来自 C# / Python / JS 的代码中仍然常见。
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
//
// `def foo(x=[])` — 列表在定义时创建一次，并在省略 x 的每次调用间共享。
// 最常被引用的 Python 陷阱之一；安全形式是 `def foo(x=None): if x is None: x = []`。
func detectorPythonMutableDefault() *Detector {
	return &Detector{
		Name:        "python-mutable-default-arg",
		Description: "Python function default value is a mutable container (list / dict / set). The container is created once at def time and shared across every call — almost certainly a bug.",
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
//
// 在 `Result` / `Option` 上的 `.unwrap()` / `.expect()`（或 `_err` / `_or_else` 变体）调用。
// 在失败路径上走向 panic — 生产代码应该使用 `?` 传播错误，
// 或显式处理 `None` / `Err` 分支。测试代码合法地使用 `.unwrap()` 来断言前置条件，
// 因此探测器默认 ExcludeTests。
func detectorRustUnwrap() *Detector {
	return &Detector{
		Name:        "unsafe-rust-unwrap",
		Description: "Rust `.unwrap()` / `.expect()` / `.unwrap_or_else()` / `.unwrap_err()` / `.expect_err()` in non-test source — panics on the failure path. Propagate with `?` or handle the `None` / `Err` branch explicitly.",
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
//
// `panic!()`, `todo!()`, `unimplemented!()`, `unreachable!()`。
// 所有命中时中止的宏调用形式。`todo!` 和 `unimplemented!` 是不完整代码
// 泄漏到非测试构建中最强烈的信号。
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
// `debug_assert_eq!`, `debug_assert_ne!`。`assert!` 系列在 release 构建中 panic；
// `debug_assert!` 系列在 `--release` 下被编译掉 —
// 两者在生成代码中出现都令人惊讶。
// 与 `panic!` 分开列出，以便代理可以保持 `panic!`
// 噪声紧凑同时仍然呈现 `assert!` 讨论。
func detectorRustAssertMacro() *Detector {
	return &Detector{
		Name:        "unsafe-rust-assert-macro",
		Description: "Rust `assert!` / `assert_eq!` / `assert_ne!` (and `debug_assert*` variants) outside tests. Plain `assert!` panics in release; `debug_assert!` is silently compiled out — both are usually a sign that an invariant should be a proper `Result` / typed error instead.",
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
//
// `unsafe { … }` 块或 `unsafe fn` 声明。每个 `unsafe` 站点都是手动审计边界；
// 呈现它们让审查者能够枚举完整集合，而无需在注释/字符串中对 `unsafe` 子字符串
// 进行可能误报的手动 grep。
func detectorRustUnsafeBlock() *Detector {
	return &Detector{
		Name:        "unsafe-rust-block",
		Description: "Rust `unsafe { … }` block or `unsafe fn` declaration. Every `unsafe` site is a hand-audit boundary — soundness obligations cannot be checked by the compiler.",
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
//
// 非测试代码中的 Python `assert` 语句。Python 的 `-O` /
// `PYTHONOPTIMIZE` 标志在字节码编译时剥离每个 `assert` —
// 因此由 `assert` 保护的生产不变量在优化部署下静默消失。
// 修复方法是显式的 `if not cond: raise <ConcreteError>`。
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
//
// 非测试源码中的 `throw <expr>`。在 async / Promise 链中抛出的异常
// 跳过所有同步处理器；抛出非 Error 值会破坏所有依赖 `.message` / `.stack` 的消费者。
// 探测器标记每个 `throw_statement`，将生产与错误处理判断留给审查者。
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
