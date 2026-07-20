# precontext/repo

`precontext/repo` discovers repository identity before Phase0 context scanning.

It derives `RepoPrefix` and workspace members from a repository root, then the
result is passed into `precontext.Scan` and `indexer.IndexConfig`.

Detection priority:

1. `go.mod` module path
2. `package.json` name
3. `Cargo.toml` package name
4. Git remote origin URL
5. directory basename

Public API:

```go
func DetectRepo(absRoot string) (string, error)
func DetectMultiRepos(absRoot string) (*DetectResult, error)
func DetectLayout(absRoot string) (*DetectResult, error)
```
