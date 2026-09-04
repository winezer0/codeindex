# commentstrip

`commentstrip` 是一个基于字符状态机的源码注释清理包，用于在不构建 AST 或 Tree-sitter 语法树的情况下移除代码注释。

## 特性

- 统一的多语言调用 API；
- 支持行注释、块注释和嵌套块注释；
- 保留字符串、字符、raw string、模板字符串和 Lua 长字符串；
- 删除注释时保留换行和 token 间隔，避免源码位置变化或 token 粘连；
- 支持按配置保留文档注释、TODO 类注释和编译器/工具指令；
- 未知语言显式返回 `ErrUnsupportedLanguage`；
- 不依赖 AST 或 Tree-sitter，适合作为轻量源码预处理组件。

## API

### `Strip`

```go
result, err := commentstrip.Strip(source, language, opts)
```

`language` 可以是语言名称、文件扩展名或文件路径，例如：

```go
result, err := commentstrip.Strip(source, "go", commentstrip.Options{})
result, err = commentstrip.Strip(source, "config.yml", commentstrip.Options{})
```

未知语言会返回 `commentstrip.ErrUnsupportedLanguage`。

### `StripComments`

```go
result, err := commentstrip.StripComments(source, "go")
```

这是使用默认严格策略的便捷 API，移除所有普通注释。

## 注释保留策略

```go
opts := commentstrip.Options{
	PreserveDocComments:    true,
	PreserveMarkedComments: true,
	PreserveDirectives:     true,
	PreserveKeywords:       []string{"custom-marker"},
}
result, err := commentstrip.Strip(source, "go", opts)
```

配置项说明：

- `PreserveDocComments`：保留 `///`、`//!`、`/**` 等文档注释；
- `PreserveMarkedComments`：保留 `TODO`、`FIXME`、`HACK`、`nolint`、`noqa` 等注释；
- `PreserveDirectives`：保留 `//go:build`、`//go:generate`、shebang 等指令；
- `PreserveKeywords`：增加自定义保留关键词。

默认配置不保留上述注释。

## 支持的语言族

| 语言族       | 示例语言                                           | 注释形式                               |
|-----------|------------------------------------------------|------------------------------------|
| C 风格      | C、C++、Go、Java、JavaScript、Rust、PHP、Swift、Kotlin | `//`、`/* ... */`                   |
| `#` 风格    | Python、Ruby、Shell、YAML、TOML、Perl、R             | `#`                                |
| SQL/短横线风格 | SQL、Ada、Elm                                    | `--`，SQL 额外支持 `/* ... */`          |
| Lua       | Lua                                            | `--`、`--[[ ... ]]`、`--[=[ ... ]=]` |
| Haskell   | Haskell                                        | `--`、嵌套 `{- ... -}`                |
| JSON 配置   | JSONC、JSON5                                    | `//`、`/* ... */`                   |
| 标记语言      | HTML、XML                                       | `<!-- ... -->`                     |

也支持使用对应的文件名或扩展名作为 `language` 参数。

## 处理规则

被移除的注释字符会替换为空格，换行符保持不变。例如：

```go
value := 1 /* comment */ next := 2
```

会保留代码位置和 token 间隔，避免直接删除注释后出现 `1next` 之类的 token 粘连。

字符串和字符字面量中的注释符号不会被处理：

```go
url := "https://example.test//path" // this is removed
```

## 设计边界

该包是词法级扫描器，不执行完整语言解析。因此以下场景可能需要对应语言的 AST 或 Tree-sitter 解析器：

- JavaScript 正则表达式中的 `//`；
- SQL 方言特有的字符串形式，例如 `$$...$$`；
- HTML 中嵌入的 JavaScript、CSS 等多语言混合语法；
- 未被当前语言配置覆盖的特殊字面量或预处理语法。

## 测试

运行本包测试：

```bash
go test ./others/commentstrip
go test -race ./others/commentstrip
go vet ./others/commentstrip
```

当前测试覆盖多语言注释、字符串边界、嵌套注释、CRLF、Unicode、选项组合、大输入和并发调用。
