# repodetect — 仓库隔离前缀自动推导

## 功能概述

`repodetect` 从仓库根路径自动推导 `repoPrefix`（仓库隔离前缀），用于多仓库场景下的符号隔离与跨仓库引用解析。

支持**单仓库模式**和 **workspace monorepo 多仓库模式**的自动探测与展开。

## 探测优先级（高 → 低）

| 优先级 | 来源 | 说明 |
|:--:|------|------|
| 1 | Git remote origin URL | 最可信，反映真实仓库身份，解析为 `org/repo` 形式 |
| 2 | `go.mod` module 路径 | Go 项目的标准标识 |
| 3 | `package.json` name 字段 | npm 项目的包名 |
| 4 | `Cargo.toml` package.name 字段 | Rust 项目的包名 |
| 5 | 目录名（basename） | 兜底策略 |

## 支持的 Git URL 格式

```
https://github.com/org/repo.git        → org/repo
git@github.com:org/repo.git             → org/repo
ssh://git@github.com/org/repo.git       → org/repo
ssh://git@github.com:22/org/repo.git    → org/repo
```

## 公共 API

```go
// RepoInfo 单个仓库的发现信息。
type RepoInfo struct {
    RootPath    string // 仓库根目录绝对路径
    RepoPrefix  string // 自动推导的仓库隔离前缀
    WorkspaceID string // 所属 workspace 标识（monorepo 展开时填充）
}

// DetectResult 自动发现结果。
type DetectResult struct {
    Repos       []RepoInfo // 仓库列表。len=1 为单仓库，len>1 为多仓库
    IsWorkspace bool       // 标记是否作为 workspace 多仓库展开
}

// DetectRepo 探测单仓库的 repoPrefix。
// 探测顺序：git remote → go.mod → package.json → Cargo.toml → dirname。
func DetectRepo(absRoot string) (string, error)

// DetectMultiRepos 探测仓库布局，自动展开 workspace monorepo 为多仓库列表。
// 非 workspace 仓库返回单元素列表。
func DetectMultiRepos(absRoot string) (*DetectResult, error)
```

## 使用示例

```go
import "github.com/winezer0/codeindex/pkg/repodetect"

// 单仓库探测
prefix, err := repodetect.DetectRepo("/home/user/myproject")
// 如果 git remote 是 git@github.com:org/myproject.git
// 返回: "org/myproject"

// 多仓库探测（自动展开 workspace）
result, err := repodetect.DetectMultiRepos("/home/user/monorepo")
// 如果是 pnpm workspace，展开为:
// {
//   Repos: [
//     {RootPath: "/home/user/monorepo/packages/web",   RepoPrefix: "web",   WorkspaceID: "monorepo"},
//     {RootPath: "/home/user/monorepo/packages/api",   RepoPrefix: "api",   WorkspaceID: "monorepo"},
//     {RootPath: "/home/user/monorepo/packages/shared", RepoPrefix: "shared", WorkspaceID: "monorepo"},
//   ],
//   IsWorkspace: true
// }

// 非 workspace 仓库
result, err := repodetect.DetectRepo("/home/user/single-repo")
// {
//   Repos: [{RootPath: "/home/user/single-repo", RepoPrefix: "org/single-repo"}],
//   IsWorkspace: false
// }
```

## Workspace 展开逻辑

```
给定路径: /home/user/monorepo（pnpm workspace）

1. workspace.Detect() 检测到 pnpm-workspace.yaml
2. workspace.ResolveMembers() 解析成员列表
3. 对每个成员调用 deriveMemberPrefix():
   - 优先读取成员 package.json 的 name 字段
   - 其次读取成员 Cargo.toml 的 package.name
   - 回退到成员目录名
4. 返回多仓库列表，WorkspaceID 统一为根目录名
```

- 有效成员 ≤1 时按单仓库处理
- 用户可通过 CLI 参数 `--repo-prefix` 和 `--workspace` 覆盖自动发现结果
