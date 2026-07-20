# projectdetect — 项目标识自动推导

## 功能概述

`projectdetect` 从任意文件路径自动推导所属项目标识（ProjectID），用于索引器和匹配器做**项目级隔离**。

核心逻辑：从文件所在目录向上查找项目配置文件（go.mod、package.json、Cargo.toml 等），将命中目录的 basename 作为 ProjectID 返回。

## 支持的标记文件

| 标记文件 | 对应语言/框架 |
|---------|-------------|
| `go.mod` | Go |
| `package.json` | TypeScript / JavaScript / Node.js |
| `Cargo.toml` | Rust |
| `pyproject.toml` | Python |
| `pom.xml` | Java / Kotlin (Maven) |
| `build.gradle` / `build.gradle.kts` | Gradle |
| `Gemfile` | Ruby |
| `mix.exs` | Elixir |
| `composer.json` | PHP |

## 公共 API

```go
// DetectProjectID 从文件路径向上查找项目配置文件，返回项目目录名作为 ProjectID。
// 找到配置文件时取该目录的 basename；未找到时返回空字符串。
func DetectProjectID(filePath string) string

// ProjectMarkers 标识项目根目录的配置文件列表。
// 外部可在 init() 中追加自定义标记以支持更多框架。
var ProjectMarkers = []string{ ... }
```

## 使用示例

```go
import "github.com/winezer0/codeindex/pkg/projectdetect"

// 推导文件所属项目
projectID := projectdetect.DetectProjectID("/home/user/myproject/src/main.go")
// 返回: "myproject"（如果 /home/user/myproject/go.mod 存在）

// 未找到项目根时返回空字符串
projectID := projectdetect.DetectProjectID("/tmp/standalone.go")
// 返回: ""

// 扩展支持的标记文件
func init() {
    projectdetect.ProjectMarkers = append(projectdetect.ProjectMarkers, "CMakeLists.txt")
}
```

## 查找逻辑

```
给定路径: /home/user/myproject/src/handler/api.go

1. 检查 /home/user/myproject/src/handler/ → 无标记文件
2. 检查 /home/user/myproject/src/         → 无标记文件
3. 检查 /home/user/myproject/             → 发现 go.mod ✓
4. 返回 filepath.Base("/home/user/myproject") → "myproject"
```

- 使用 `visited` map 防止循环（处理符号链接等场景）
- 到达文件系统根目录（`/` 或 `.`）时停止查找
