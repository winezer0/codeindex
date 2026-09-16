# `codeindex/indexer/language`

## 职责

提供索引器使用的语言级适配规则，当前包括 Rust 相关语言名称、扩展名和解析选项辅助逻辑。

## 不负责

本包不读取文件、不执行源码变换、不注册 parser、不计算 CodeUnit，也不写入图或判断 Scope。

## 主要类型和 API

- `ResolveRustCodeUnit`：计算 Rust crate/module CodeUnit。
- `ResolveRustCrateIdentity`、`RustCrateRoot`：计算 Rust crate 身份和源码根。
- `ResolveRustAccessRoot`：解析 Rust 模块访问根。

具体 API 以 Go 文档为准；新增公开函数必须使用英文注释。

## 输入与输出

输入是文件路径、语言标识或语言配置；输出是规范化语言信息和解析辅助配置。未知语言保持未知，不推测候选语言。

## 依赖方向与数据流

本包只依赖 parser 和语言基础定义；`internal/preparse`、`internal/identity` 或根包可调用它，语言包不依赖根包，也不参与图写入。

## 测试

```text
go test ./indexer/language -count=1
```

## 限制

语言支持取决于已注册 parser 和本包已有规则；不会替代内容探测、Shebang 识别或解析器本身的错误恢复。
