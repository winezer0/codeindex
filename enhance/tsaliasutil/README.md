# tsaliasutil - TypeScript Path Alias Resolution Utilities

`tsaliasutil` 是 indexer 的工具包，提供 TypeScript 路径别名解析功能，封装了 `semantic/tsalias` 包，支持缓存和多仓库隔离。

## 功能特性

- ✅ **全局缓存**：自动缓存 tsalias.Collection，避免重复解析 tsconfig.json
- ✅ **多仓库支持**：通过 repoPrefix 实现不同仓库的别名映射隔离
- ✅ **最长前缀匹配**：`@components/*` 优先于 `@/*`
- ✅ **相对路径解析**：自动处理 `./` 和 `../` 开头的相对导入
- ✅ **裸模块解析**：解析 `@components/Button` 等路径别名

## 快速开始

### 1. 创建 Resolver

```go
import "github.com/zzet/gortex/internal/indexer/tsaliasutil"

resolver := tsaliasutil.New()
```

### 2. 加载 tsconfig.json

```go
// 单仓库模式
coll := resolver.LoadCollection("", "/path/to/repo")

// 多仓库模式
coll := resolver.LoadCollection("github.com/org/repo", "/path/to/repo")
```

### 3. 获取文件的别名映射

```go
aliasMap, prefix := resolver.FindForFile(
    "github.com/org/repo/src/app.ts",  // 文件路径
    "github.com/org/repo",              // 仓库前缀
    "/path/to/repo",                    // 仓库根路径
)

if aliasMap == nil {
    // 该文件没有对应的 tsconfig.json
}
```

### 4. 解析模块路径

```go
// 相对路径
resolved := resolver.ResolveModulePath("./utils", "src/components", nil, "")
// 结果: "src/components/utils"

// 裸模块（使用别名）
resolved := resolver.ResolveModulePath("@components/Button", "src", aliasMap, "")
// 结果: "src/components/Button"（如果 tsconfig.json 定义了 "@components/*": ["src/components/*"]）
```

## 在 Indexer 中的集成

tsaliasutil 已自动集成到 indexer 的索引流程中：

```go
// internal/indexer/indexer.go
func (idx *Indexer) runPostParsePasses() {
    // ... 其他解析步骤
    
    // 解析 TypeScript 路径别名
    idx.resolveTypeScriptAliases()
    
    // ... 语义增强
}
```

**无需额外配置**，indexer 会自动：
1. 检测 tsconfig.json / jsconfig.json
2. 解析所有 TypeScript/JavaScript 文件的导入
3. 创建引用边（EdgeReferences）

## tsconfig.json 示例

```json
{
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      "@/*": ["src/*"],
      "@components/*": ["src/components/*"],
      "@utils/*": ["src/utils/*"],
      "@api/*": ["src/api/*"]
    }
  }
}
```

## API 参考

### `New() *Resolver`

创建新的 tsalias 解析器。

### `(r *Resolver) LoadCollection(repoPrefix, rootPath string) *tsalias.Collection`

加载并缓存 tsalias.Collection。如果找不到 tsconfig.json/jsconfig.json，返回 nil。

### `(r *Resolver) FindForFile(srcFile, repoPrefix, rootPath string) (*tsalias.Map, string)`

查找源文件对应的别名映射。返回映射和仓库前缀。

### `(r *Resolver) ResolveModulePath(modulePath, srcDir string, aliasMap *tsalias.Map, repoPrefix string) string`

解析模块路径为文件路径。支持相对路径和裸模块。

### `(r *Resolver) ClearCache()`

清除所有缓存（用于测试）。

## 性能优化

- **全局缓存**：tsalias.Collection 按仓库前缀缓存，避免重复解析
- **懒加载**：只在需要时加载 tsconfig.json
- **并发安全**：所有缓存操作使用互斥锁保护

## 测试

```bash
go test ./internal/indexer/tsaliasutil/... -v
```

## 相关文件

- `resolver.go` - 核心实现
- `resolver_test.go` - 单元测试
- `../tsalias_resolve.go` - indexer 集成代码
