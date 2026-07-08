# tsalias 包调用逻辑分析与新版本集成方案

> **分析时间**: 2026-06-21  
> **分析对象**: `internal/semantic/tsalias` 包  
> **目标**: 理解旧版调用逻辑，设计新版本集成方案

---

## 一、tsalias 包功能概述

### 1.1 核心功能

`tsalias` 包用于解析 `tsconfig.json` / `jsconfig.json` 中声明的 TypeScript/JavaScript 路径别名，将别名导入转换为索引器可识别的仓库相对路径。

**支持的配置格式**：

```json
{
  "compilerOptions": {
    "baseUrl": "./src",
    "paths": {
      "@/*": ["lib/*"],
      "@components/*": ["src/components/*"],
      "$utils": ["src/util/index.ts"]
    }
  }
}
```

### 1.2 核心数据结构

```go
// Alias: 单个别名规则
type Alias struct {
    AliasPrefix string        // 别名前缀（* 之前）
    AliasSuffix string        // 别名后缀（* 之后）
    TargetPrefix string       // 目标前缀
    TargetSuffix string       // 目标后缀
    Targets     []AliasTarget // 所有目标（支持多路径）
    HasWildcard bool          // 是否包含通配符 *
}

// Map: 单个 tsconfig 的别名集合
type Map struct {
    Entries   []Alias  // 别名列表
    BaseURL   string   // baseUrl 配置
    DirPrefix string   // 配置文件所在目录
    repoRoot  string   // 仓库根目录（绝对路径）
}

// Collection: 多个 tsconfig 的聚合
type Collection struct {
    scopes []*Map  // 按 DirPrefix 长度降序排序
}
```

### 1.3 核心 API

| 函数 | 签名 | 说明 |
|------|------|------|
| **Load** | `func Load(repoRoot string) *Collection` | 扫描仓库中所有 tsconfig/jsconfig，返回别名集合 |
| **FindForFile** | `func (c *Collection) FindForFile(relPath string) *Map` | 找到离文件最近的祖先 tsconfig |
| **Resolve** | `func Resolve(m *Map, modulePath string) string` | 将模块路径解析为仓库相对路径 |

---

## 二、旧版本 indexer 调用逻辑分析

### 2.1 调用场景

旧版主要在 **Contract Import Resolve**（合约导入解析）中使用 tsalias，解决以下问题：

**问题场景**：TypeScript 项目中存在同名类型

```
web/src/lib/schema.ts         → type DashboardSnapshot = { ... }
web/src/lib/types.ts          → interface DashboardSnapshot { ... }
web/src/pages/dashboard.ts    → import { DashboardSnapshot } from '@/lib/schema'
```

当合约提取器发现 `DashboardSnapshot` 类型引用时，图中有 2 个候选节点。只有通过解析 `import` 语句中的 `@/lib/schema` 别名，才能确定实际引用的是 `schema.ts` 中的类型。

### 2.2 完整调用链路

```
MultiIndexer.disambiguateBareTypesViaImports()
  │
  ├─ 遍历所有合约（contracts）
  │   └─ 检查是否有未解析的 bare type（不含 :: 的类型名）
  │
  ├─ resolveBareTypeViaImports()
  │   ├─ 查找同名候选节点（g.FindNodesByName(name)）
  │   ├─ 解析源文件的 import 语句
  │   │   └─ parseImportsFor() → 分发到 TS/Rust 解析器
  │   │       ├─ Rust: parseRustImports()
  │   │       └─ TS:   parseTSImports()
  │   │           └─ tsAliasMapFor() ← 获取 tsalias 别名映射
  │   │               └─ loadTSAliasCollection() ← 加载并缓存
  │   │                   └─ tsalias.Load(rootPath)
  │   │                       └─ collection.FindForFile(relPath)
  │   │
  │   ├─ resolveTSModulePath() ← 解析模块路径
  │   │   ├─ 相对路径（./foo, ../bar）→ 直接拼接
  │   │   └─ 裸模块（@/lib/foo）→ tsalias.Resolve(aliasMap, modulePath)
  │   │
  │   └─ followReExportChain() ← 跟踪 re-export 链
  │       └─ parseTSReExports() → 解析 export ... from 语句
  │
  └─ 匹配候选节点的 FilePath → 确定唯一引用
```

### 2.3 关键代码片段

#### 1. tsalias 缓存机制

```go
// 全局缓存：按 repoPrefix 缓存 Collection
var (
    tsAliasCache   = map[string]*tsalias.Collection{}
    tsAliasCacheMu sync.Mutex
)

func loadTSAliasCollection(prefix, rootPath string) *tsalias.Collection {
    tsAliasCacheMu.Lock()
    defer tsAliasCacheMu.Unlock()
    
    // 缓存命中
    if c, ok := tsAliasCache[prefix]; ok {
        return c
    }
    
    // 加载并缓存
    c := tsalias.Load(rootPath)
    tsAliasCache[prefix] = c
    return c
}
```

#### 2. 获取文件的别名映射

```go
func (mi *MultiIndexer) tsAliasMapFor(srcFile string) (*tsalias.Map, string) {
    if srcFile == "" {
        return nil, ""
    }
    
    // 遍历所有仓库元数据
    for _, m := range mi.AllMetadata() {
        prefix := m.RepoPrefix
        if prefix == "" || !strings.HasPrefix(srcFile, prefix+"/") {
            continue
        }
        
        // 加载该仓库的 tsalias Collection
        coll := loadTSAliasCollection(prefix, m.RootPath)
        if coll == nil {
            return nil, prefix
        }
        
        // 找到离文件最近的 tsconfig
        rel := strings.TrimPrefix(srcFile, prefix+"/")
        return coll.FindForFile(path.Dir(rel)), prefix
    }
    return nil, ""
}
```

#### 3. 解析 TypeScript 导入

```go
func parseTSImports(src, srcFile string, aliasMap *tsalias.Map, repoPrefix string) map[string]string {
    matches := tsImportRe.FindAllStringSubmatch(src, -1)
    if len(matches) == 0 {
        return nil
    }
    
    out := map[string]string{}
    srcDir := path.Dir(srcFile)
    
    for _, m := range matches {
        modulePath := m[4]  // 模块路径（如 '@/lib/api'）
        
        // 解析模块路径（相对路径 or 别名）
        resolved := resolveTSModulePath(modulePath, srcDir, aliasMap, repoPrefix)
        if resolved == "" {
            continue
        }
        
        // 提取导入的名称
        for _, name := range splitTSImportClause(m[1]) {
            out[name] = resolved
        }
    }
    return out
}
```

#### 4. 模块路径解析（核心）

```go
func resolveTSModulePath(modulePath, srcDir string, aliasMap *tsalias.Map, repoPrefix string) string {
    if modulePath == "" {
        return ""
    }
    
    // 1. 相对路径（./foo, ../bar）
    if strings.HasPrefix(modulePath, "./") || strings.HasPrefix(modulePath, "../") {
        joined := path.Clean(path.Join(srcDir, modulePath))
        switch path.Ext(joined) {
        case ".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs", ".svelte", ".vue":
            return joined
        }
        return joined + ".ts"  // 默认补 .ts
    }
    
    // 2. 裸模块（@/lib/foo）→ 使用 tsalias 解析
    if aliasMap == nil {
        return ""
    }
    
    repoRel := tsalias.Resolve(aliasMap, modulePath)
    if repoRel == "" {
        return ""
    }
    
    // 添加 repoPrefix
    full := repoRel
    if repoPrefix != "" {
        full = repoPrefix + "/" + repoRel
    }
    
    // 补扩展名
    switch path.Ext(full) {
    case ".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs", ".svelte", ".vue":
        return full
    }
    return full + ".ts"
}
```

### 2.4 调用时序图

```
索引开始
  │
  ├─ Phase 1: 文件解析（parseFileBatch）
  │   └─ 生成节点/边（含合约节点）
  │
  ├─ Phase 2: 边解析（ResolveAll）
  │   └─ 解析 import/reference 边
  │
  ├─ Phase 3: 合约类型消歧（disambiguateBareTypesViaImports）
  │   │
  │   ├─ [首次调用] tsalias.Load(repoRoot)
  │   │   └─ 扫描所有 tsconfig.json
  │   │   └─ 解析 paths 配置
  │   │   └─ 返回 Collection（缓存）
  │   │
  │   ├─ 遍历合约节点
  │   │   └─ 检查是否有 bare type（如 "DashboardSnapshot"）
  │   │
  │   ├─ 读取合约源文件
  │   │   └─ 解析 import 语句
  │   │       └─ tsAliasMapFor(srcFile)
  │   │           └─ collection.FindForFile(relPath)
  │   │
  │   ├─ resolveTSModulePath('@/lib/schema')
  │   │   └─ tsalias.Resolve(aliasMap, '@/lib/schema')
  │   │       └─ 最长前缀匹配：@/* → lib/*
  │   │       └─ 填充：lib/schema
  │   │       └─ 拼接 baseUrl：src/lib/schema
  │   │
  │   └─ 匹配候选节点 FilePath
  │       └─ "web/src/lib/schema.ts" → 唯一匹配 ✅
  │
  └─ Phase 4: 构建搜索索引
```

---

## 三、新版本缺失分析

### 3.1 当前状态

| 功能 | 旧版 | 新版 | 影响 |
|------|------|------|------|
| **tsalias 导入** | ✅ `parser/tsalias` | ❌ 未导入 | 无法解析 TS 别名 |
| **别名缓存** | ✅ 全局缓存 | ❌ 无缓存 | 重复扫描 tsconfig |
| **类型消歧** | ✅ disambiguateBareTypesViaImports | ❌ 未实现 | 同名类型无法区分 |
| **Re-export 跟踪** | ✅ followReExportChain | ❌ 未实现 | 无法解析 barrel export |
| **多仓库支持** | ✅ 按 repoPrefix 隔离 | ⚠️ 支持（通过 roots） | 需适配 |

### 3.2 影响场景

#### 场景 1：TypeScript Monorepo

```
packages/
  ├─ web/
  │   ├─ tsconfig.json  →  "@/*": ["src/*"]
  │   └─ src/
  │       ├─ api/
  │       │   └─ user.ts  →  export interface User { ... }
  │       └─ pages/
  │           └─ user.ts  →  import { User } from '@/api/user'
  │
  └─ admin/
      ├─ tsconfig.json  →  "@/*": ["lib/*"]
      └─ lib/
          └─ user.ts  →  export class User { ... }
```

**问题**：
- `web/src/pages/user.ts` 中的 `User` 应该指向 `web/src/api/user.ts`
- `admin/lib/user.ts` 中的 `User` 是另一个类型
- **没有 tsalias 解析**：索引器无法区分，可能错误关联

#### 场景 2：合约提取

```typescript
// src/api/user.controller.ts
@Get('/users')
async getUsers(): Promise<UserResponse> { ... }

// src/types/user.ts
export interface UserResponse { ... }

// src/api/user.service.ts  
export class UserResponse { ... }  // 同名类
```

**问题**：
- HTTP 合约提取器发现 `UserResponse` 类型引用
- 图中有 2 个候选节点（interface 和 class）
- **没有 import 解析**：无法确定合约实际引用的是哪个 `UserResponse`

---

## 四、新版本集成方案

### 4.1 方案架构

```
internal/indexer/
  ├─ indexer.go
  │   └─ runPostParsePasses()
  │       ├─ resolver.ResolveAll()
  │       ├─ materializeDataflowParams()
  │       ├─ resolver.InferImplements()
  │       ├─ resolver.InferOverrides()
  │       └─ resolveTypeScriptAliases()  ← 新增
  │
  ├─ tsalias.go  ← 新增文件
  │   ├─ tsAliasCache（缓存）
  │   ├─ loadTSAliasCollection()
  │   ├─ tsAliasMapFor()
  │   ├─ parseTSImports()
  │   ├─ resolveTSModulePath()
  │   └─ disambiguateBareTypes()
  │
  └─ config.go
      └─ IndexConfig
          └─ EnableTypeScriptAlias bool  ← 新增配置
```

### 4.2 实现细节

#### 步骤 1：添加配置项

```go
// internal/indexer/config.go
type IndexConfig struct {
    // ... 现有字段 ...
    
    // EnableTypeScriptAlias 控制是否解析 TypeScript 路径别名
    // 默认开启，对 TypeScript/JavaScript 项目自动检测 tsconfig.json
    EnableTypeScriptAlias bool
}

func DefaultConfig() IndexConfig {
    return IndexConfig{
        // ... 现有配置 ...
        EnableTypeScriptAlias: true,  // 默认开启
    }
}
```

#### 步骤 2：创建 tsalias.go

```go
// internal/indexer/tsalias.go
package indexer

import (
    "path"
    "strings"
    "sync"

    "github.com/zzet/gortex/internal/graph/graph_store"
    "github.com/zzet/gortex/internal/parser/basetypes"
    "github.com/zzet/gortex/internal/semantic/tsalias"
    "go.uber.org/zap"
)

// tsAliasCache caches the per-repo Collection of tsconfig/jsconfig
// alias maps. Loaded lazily on first lookup for a repoPrefix and
// reused across all import resolutions in the same session.
var (
    tsAliasCache   = map[string]*tsalias.Collection{}
    tsAliasCacheMu sync.Mutex
)

// loadTSAliasCollection loads and caches the alias collection for a repo.
func (idx *Indexer) loadTSAliasCollection(prefix, rootPath string) *tsalias.Collection {
    tsAliasCacheMu.Lock()
    defer tsAliasCacheMu.Unlock()
    
    if c, ok := tsAliasCache[prefix]; ok {
        return c
    }
    
    idx.logger.Info("loading TypeScript alias collection",
        zap.String("repoPrefix", prefix),
        zap.String("rootPath", rootPath))
    
    c := tsalias.Load(rootPath)
    tsAliasCache[prefix] = c
    
    if c != nil {
        idx.logger.Info("TypeScript alias collection loaded",
            zap.String("repoPrefix", prefix),
            zap.Int("scopeCount", len(c.Maps())))
    }
    
    return c
}

// tsAliasMapFor returns the alias map for the nearest ancestor scope of srcFile.
func (idx *Indexer) tsAliasMapFor(srcFile string) (*tsalias.Map, string) {
    if srcFile == "" || idx.rootPath == "" {
        return nil, ""
    }
    
    // 单仓库模式
    if idx.repoPrefix == "" {
        coll := idx.loadTSAliasCollection("", idx.rootPath)
        if coll == nil {
            return nil, ""
        }
        return coll.FindForFile(srcFile), idx.repoPrefix
    }
    
    // 多仓库模式
    if !strings.HasPrefix(srcFile, idx.repoPrefix+"/") {
        return nil, idx.repoPrefix
    }
    
    coll := idx.loadTSAliasCollection(idx.repoPrefix, idx.rootPath)
    if coll == nil {
        return nil, idx.repoPrefix
    }
    
    rel := strings.TrimPrefix(srcFile, idx.repoPrefix+"/")
    return coll.FindForFile(path.Dir(rel)), idx.repoPrefix
}

// resolveTypeScriptAliases resolves bare type references in TypeScript/JavaScript
// contracts by parsing import statements and tsconfig path aliases.
func (idx *Indexer) resolveTypeScriptAliases() {
    if !idx.config.EnableTypeScriptAlias {
        idx.logger.Debug("TypeScript alias resolution disabled")
        return
    }
    
    idx.logger.Info("resolving TypeScript aliases")
    
    // 缓存源文件内容
    srcCache := make(map[string][]byte)
    importCache := make(map[string]map[string]string)
    
    // 遍历所有合约节点
    contracts := idx.findContractNodes()
    for _, contract := range contracts {
        if !isTypeScriptFile(contract.FilePath) {
            continue
        }
        
        idx.disambiguateContractTypes(contract, srcCache, importCache)
    }
}

// findContractNodes returns all KindContract nodes in the graph.
func (idx *Indexer) findContractNodes() []*basetypes.Node {
    var contracts []*basetypes.Node
    for _, n := range idx.graph.AllNodes() {
        if n != nil && n.Kind == basetypes.KindContract {
            contracts = append(contracts, n)
        }
    }
    return contracts
}

// isTypeScriptFile checks if the file is a TypeScript/JavaScript source file.
func isTypeScriptFile(filePath string) bool {
    switch path.Ext(filePath) {
    case ".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs", ".svelte", ".vue":
        return true
    }
    return false
}

// disambiguateContractTypes resolves bare type references in a contract's metadata.
func (idx *Indexer) disambiguateContractTypes(
    contract *basetypes.Node,
    srcCache map[string][]byte,
    importCache map[string]map[string]string,
) {
    if contract.Meta == nil {
        return
    }
    
    // 检查需要解析的类型字段
    for _, key := range []string{"response_type", "request_type"} {
        name, ok := contract.Meta[key].(string)
        if !ok || name == "" || strings.Contains(name, "::") {
            continue  // 已解析或不需要解析
        }
        
        resolved := idx.resolveBareType(contract.FilePath, name, srcCache, importCache)
        if resolved != "" {
            contract.Meta[key] = resolved
            idx.logger.Debug("resolved bare type via import",
                zap.String("contract", contract.ID),
                zap.String("type", name),
                zap.String("resolved", resolved))
        }
    }
}

// resolveBareType looks up a bare type name among candidates and returns
// the unambiguous match reachable via an import statement.
func (idx *Indexer) resolveBareType(
    srcFile, name string,
    srcCache map[string][]byte,
    importCache map[string]map[string]string,
) string {
    // 1. 查找同名候选节点
    candidates := idx.findNodesByName(name)
    if len(candidates) < 2 {
        return ""  // 0 或 1 个候选，无需消歧
    }
    
    // 2. 过滤出类型节点
    var typed []*basetypes.Node
    for _, n := range candidates {
        if n.Kind == basetypes.KindType || n.Kind == basetypes.KindInterface {
            typed = append(typed, n)
        }
    }
    if len(typed) < 2 {
        return ""
    }
    
    // 3. 解析源文件的 import 语句
    imports := idx.parseImports(srcFile, srcCache, importCache)
    if len(imports) == 0 {
        return ""
    }
    
    // 4. 查找 import 的目标文件
    wantFile, ok := imports[name]
    if !ok {
        return ""
    }
    
    // 5. 跟踪 re-export 链
    reachable := idx.followReExportChain(wantFile, name, srcCache)
    
    // 6. 匹配候选节点
    for _, n := range typed {
        if reachable[n.FilePath] {
            return n.ID
        }
    }
    
    return ""
}

// findNodesByName finds all nodes with the given name.
func (idx *Indexer) findNodesByName(name string) []*basetypes.Node {
    var nodes []*basetypes.Node
    for _, n := range idx.graph.AllNodes() {
        if n != nil && n.Name == name {
            nodes = append(nodes, n)
        }
    }
    return nodes
}

// parseImports parses import statements from a TypeScript/JavaScript source file.
func (idx *Indexer) parseImports(
    srcFile string,
    srcCache map[string][]byte,
    importCache map[string]map[string]string,
) map[string]string {
    if imports, ok := importCache[srcFile]; ok {
        return imports
    }
    
    src := idx.readSource(srcFile, srcCache)
    if len(src) == 0 {
        importCache[srcFile] = nil
        return nil
    }
    
    aliasMap, aliasPrefix := idx.tsAliasMapFor(srcFile)
    imports := parseTSImports(string(src), srcFile, aliasMap, aliasPrefix)
    importCache[srcFile] = imports
    
    return imports
}

// readSource reads file bytes through the per-pass cache.
func (idx *Indexer) readSource(file string, srcCache map[string][]byte) []byte {
    if src, hit := srcCache[file]; hit {
        return src
    }
    
    fullPath := path.Join(idx.rootPath, strings.TrimPrefix(file, idx.repoPrefix+"/"))
    data, err := os.ReadFile(fullPath)
    if err != nil {
        srcCache[file] = nil
        return nil
    }
    
    srcCache[file] = data
    return data
}

// followReExportChain follows re-export chains from startFile to find
// all concrete file paths reachable for the given name.
func (idx *Indexer) followReExportChain(
    startFile, name string,
    srcCache map[string][]byte,
) map[string]bool {
    reachable := make(map[string]bool)
    
    // 添加初始候选文件
    for _, c := range tsFileCandidates(startFile) {
        reachable[c] = true
    }
    
    // BFS 跟踪 re-export 链
    type step struct{ file, name string }
    seen := map[step]bool{{startFile, name}: true}
    queue := []step{{startFile, name}}
    
    const maxDepth = 8
    for depth := 0; depth < maxDepth && len(queue) > 0; depth++ {
        var next []step
        
        for _, s := range queue {
            var src []byte
            var srcPath string
            
            for _, c := range tsFileCandidates(s.file) {
                if data := idx.readSource(c, srcCache); len(data) > 0 {
                    src, srcPath = data, c
                    break
                }
            }
            if len(src) == 0 {
                continue
            }
            
            // 解析 re-export 语句
            aliasMap, aliasPrefix := idx.tsAliasMapFor(srcPath)
            reExports := parseTSReExports(string(src), srcPath, aliasMap, aliasPrefix)
            
            for _, re := range reExports {
                var want string
                if re.star {
                    want = s.name
                } else if orig, ok := re.names[s.name]; ok {
                    want = orig
                }
                if want == "" {
                    continue
                }
                
                for _, c := range tsFileCandidates(re.fromFile) {
                    reachable[c] = true
                }
                
                st := step{file: re.fromFile, name: want}
                if !seen[st] {
                    seen[st] = true
                    next = append(next, st)
                }
            }
        }
        
        queue = next
    }
    
    return reachable
}
```

#### 步骤 3：添加导入解析辅助函数

```go
// internal/indexer/tsalias.go（续）

import (
    "path"
    "regexp"
    "strings"
)

// tsImportRe matches `import { A, B as C } from '...'`,
// `import type { A } from '...'`, `import A from '...'`, and
// `import * as A from '...'`.
var tsImportRe = regexp.MustCompile(
    `(?m)^\s*import\s+(?:type\s+)?(?:\{([^}]*)\}|([A-Za-z_$][\w$]*|\*\s+as\s+[A-Za-z_$][\w$]*))(?:\s*,\s*\{([^}]*)\})?\s+from\s+['"]([^'"]+)['"]`,
)

// parseTSImports parses import statements and returns name → file path.
func parseTSImports(src, srcFile string, aliasMap *tsalias.Map, repoPrefix string) map[string]string {
    matches := tsImportRe.FindAllStringSubmatch(src, -1)
    if len(matches) == 0 {
        return nil
    }
    
    out := make(map[string]string)
    srcDir := path.Dir(srcFile)
    
    for _, m := range matches {
        named := m[1]
        defaultOrStar := m[2]
        extraNamed := m[3]
        modulePath := m[4]
        
        resolved := resolveTSModulePath(modulePath, srcDir, aliasMap, repoPrefix)
        if resolved == "" {
            continue
        }
        
        for _, name := range splitTSImportClause(named) {
            out[name] = resolved
        }
        for _, name := range splitTSImportClause(extraNamed) {
            out[name] = resolved
        }
        if defaultOrStar != "" {
            ident := defaultOrStar
            if strings.HasPrefix(ident, "*") {
                if i := strings.LastIndex(ident, " "); i >= 0 {
                    ident = strings.TrimSpace(ident[i+1:])
                }
            }
            if ident != "" {
                out[ident] = resolved
            }
        }
    }
    
    return out
}

// splitTSImportClause unpacks an import list like `Foo, Bar as Baz, type Qux`
// into the local-binding names.
func splitTSImportClause(body string) []string {
    if body == "" {
        return nil
    }
    
    parts := strings.Split(body, ",")
    out := make([]string, 0, len(parts))
    
    for _, raw := range parts {
        entry := strings.TrimSpace(raw)
        if entry == "" {
            continue
        }
        entry = strings.TrimPrefix(entry, "type ")
        entry = strings.TrimSpace(entry)
        if i := strings.Index(entry, " as "); i >= 0 {
            entry = strings.TrimSpace(entry[i+4:])
        }
        if entry != "" {
            out = append(out, entry)
        }
    }
    
    return out
}

// resolveTSModulePath resolves a module specifier to a repo-prefixed file path.
func resolveTSModulePath(modulePath, srcDir string, aliasMap *tsalias.Map, repoPrefix string) string {
    if modulePath == "" {
        return ""
    }
    
    // 1. 相对路径
    if strings.HasPrefix(modulePath, "./") || strings.HasPrefix(modulePath, "../") {
        joined := path.Clean(path.Join(srcDir, modulePath))
        switch path.Ext(joined) {
        case ".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs", ".svelte", ".vue":
            return joined
        }
        return joined + ".ts"
    }
    
    // 2. 裸模块 → 使用 tsalias 解析
    if aliasMap == nil {
        return ""
    }
    
    repoRel := tsalias.Resolve(aliasMap, modulePath)
    if repoRel == "" {
        return ""
    }
    
    full := repoRel
    if repoPrefix != "" {
        full = repoPrefix + "/" + repoRel
    }
    
    switch path.Ext(full) {
    case ".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs", ".svelte", ".vue":
        return full
    }
    return full + ".ts"
}

// tsReExportRe matches `export ... from '...'` re-export statements.
var tsReExportRe = regexp.MustCompile(
    `export\s+(?:type\s+)?(?:(\*(?:\s+as\s+\w+)?)|\{([^}]*)\})\s*from\s*['"]([^'"]+)['"]`)

// tsReExport represents one parsed re-export statement.
type tsReExport struct {
    star     bool
    names    map[string]string
    fromFile string
}

// parseTSReExports parses re-export statements from a TS/JS source file.
func parseTSReExports(src, srcFile string, aliasMap *tsalias.Map, repoPrefix string) []tsReExport {
    matches := tsReExportRe.FindAllStringSubmatch(src, -1)
    if len(matches) == 0 {
        return nil
    }
    
    srcDir := path.Dir(srcFile)
    var out []tsReExport
    
    for _, m := range matches {
        resolved := resolveTSModulePath(m[3], srcDir, aliasMap, repoPrefix)
        if resolved == "" {
            continue
        }
        
        re := tsReExport{fromFile: resolved}
        if strings.TrimSpace(m[1]) == "*" {
            re.star = true
            out = append(out, re)
            continue
        }
        if m[1] != "" {
            continue  // `export * as ns` — namespace re-export
        }
        
        re.names = make(map[string]string)
        for _, raw := range strings.Split(m[2], ",") {
            entry := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "type "))
            if entry == "" {
                continue
            }
            orig, exported := entry, entry
            if i := strings.Index(entry, " as "); i >= 0 {
                orig = strings.TrimSpace(entry[:i])
                exported = strings.TrimSpace(entry[i+4:])
            }
            if orig != "" && exported != "" {
                re.names[exported] = orig
            }
        }
        if len(re.names) > 0 {
            out = append(out, re)
        }
    }
    
    return out
}

// tsFileCandidates expands a resolved TS/JS module path into concrete file paths.
func tsFileCandidates(resolved string) []string {
    if resolved == "" {
        return nil
    }
    
    stem := resolved
    switch path.Ext(resolved) {
    case ".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs", ".svelte", ".vue":
        stem = strings.TrimSuffix(resolved, path.Ext(resolved))
    }
    
    out := []string{resolved}
    for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".d.ts", ".mts", ".cts"} {
        out = append(out, stem+ext, stem+"/index"+ext)
    }
    for _, ext := range []string{".svelte", ".vue"} {
        out = append(out, stem+ext)
    }
    
    // 去重
    seen := make(map[string]bool, len(out))
    uniq := out[:0]
    for _, c := range out {
        if !seen[c] {
            seen[c] = true
            uniq = append(uniq, c)
        }
    }
    
    return uniq
}
```

#### 步骤 4：在 runPostParsePasses 中调用

```go
// internal/indexer/indexer.go
func (idx *Indexer) runPostParsePasses() {
    // Resolve edges (imports, references).
    if idx.resolver == nil {
        idx.resolver = resolver.New(idx.graph)
    }
    idx.resolver.ResolveAll()

    // Materialize dataflow parameters (EdgeArgOf/EdgeReturnsTo → KindParam).
    idx.materializeDataflowParams()

    // Infer interface implementations and method overrides.
    idx.resolver.InferImplements()
    idx.resolver.InferOverrides()

    // TypeScript alias resolution (消歧 bare type 引用)
    idx.resolveTypeScriptAliases()

    // Semantic enrichment.
    if idx.semanticMgr != nil {
        roots := map[string]string{idx.config.RepoPrefix: idx.rootPath}
        if results, err := idx.semanticMgr.EnrichAll(idx.graph, roots); err != nil {
            idx.logger.Warn("semantic enrichment failed", zap.Error(err))
        } else if len(results) > 0 {
            idx.logger.Info("semantic enrichment completed",
                zap.Int("providers", len(results)))
        }
    }
}
```

### 4.3 配置示例

```yaml
# .gortex.yaml
indexer:
  enable_typescript_alias: true  # 默认开启
  
  # 可选：禁用特定仓库的别名解析
  repos:
    - prefix: "legacy-monorepo"
      enable_typescript_alias: false  # 老旧项目无 tsconfig
```

---

## 五、测试方案

### 5.1 单元测试

```go
// internal/indexer/tsalias_test.go
package indexer

import (
    "testing"
    
    "github.com/zzet/gortex/internal/semantic/tsalias"
    "github.com/stretchr/testify/assert"
)

func TestParseTSImports(t *testing.T) {
    src := `
        import { User } from '@/api/user'
        import type { Response } from '@/types'
        import express from 'express'
        import * as utils from './utils'
    `
    
    aliasMap := &tsalias.Map{
        Entries: []tsalias.Alias{
            {
                AliasPrefix:  "@/",
                TargetPrefix: "src/",
                HasWildcard:  true,
            },
        },
    }
    
    imports := parseTSImports(src, "src/pages/index.ts", aliasMap, "web")
    
    assert.Equal(t, "web/src/api/user.ts", imports["User"])
    assert.Equal(t, "web/src/types.ts", imports["Response"])
    assert.Equal(t, "web/src/utils.ts", imports["utils"])
    assert.NotContains(t, imports, "express")  // 第三方库，跳过
}

func TestResolveTSModulePath(t *testing.T) {
    aliasMap := &tsalias.Map{
        Entries: []tsalias.Alias{
            {
                AliasPrefix:  "@components/",
                TargetPrefix: "src/components/",
                HasWildcard:  true,
            },
            {
                AliasPrefix:  "@/",
                TargetPrefix: "src/",
                HasWildcard:  true,
            },
        },
    }
    
    // 相对路径
    assert.Equal(t, "src/pages/user.ts",
        resolveTSModulePath("./user", "src/api", nil, ""))
    
    // 别名路径（最长前缀匹配）
    assert.Equal(t, "src/components/Button.ts",
        resolveTSModulePath("@components/Button", "src", aliasMap, ""))
    
    // 别名路径
    assert.Equal(t, "src/api/user.ts",
        resolveTSModulePath("@/api/user", "src", aliasMap, ""))
    
    // 无别名映射
    assert.Equal(t, "",
        resolveTSModulePath("react", "src", nil, ""))
}

func TestFollowReExportChain(t *testing.T) {
    // 测试 re-export 链跟踪
    // export { User } from './user'
    // export * from './types'
}
```

### 5.2 集成测试

```go
func TestTypeScriptAliasResolution(t *testing.T) {
    // 创建测试仓库
    dir := t.TempDir()
    
    // tsconfig.json
    writeJSON(dir+"/tsconfig.json", map[string]interface{}{
        "compilerOptions": map[string]interface{}{
            "baseUrl": "./src",
            "paths": map[string][]string{
                "@/*":       {"lib/*"},
                "@api/*":    {"api/*"},
            },
        },
    })
    
    // src/lib/types.ts
    writeFile(dir+"/src/lib/types.ts", `
        export interface UserResponse { id: number }
    `)
    
    // src/api/user.controller.ts
    writeFile(dir+"/src/api/user.controller.ts", `
        import { UserResponse } from '@/lib/types'
        
        @Get('/users')
        async getUsers(): Promise<UserResponse> { ... }
    `)
    
    // 索引
    idx := newIndexer(dir)
    result, err := idx.IndexCtx(context.Background(), dir)
    assert.NoError(t, err)
    
    // 验证合约类型已解析
    contract := findContract(idx.graph, "GET::/users")
    assert.Equal(t, "src/lib/types.ts::UserResponse",
        contract.Meta["response_type"])
}
```

---

## 六、性能优化

### 6.1 缓存策略

```go
// 全局缓存（跨索引会话）
var (
    tsAliasCache   = map[string]*tsalias.Collection{}
    tsAliasCacheMu sync.Mutex
)

// 会话级缓存（单次索引内）
type tsAliasSession struct {
    srcCache    map[string][]byte          // 源文件内容
    importCache map[string]map[string]string // 解析结果
}

func (idx *Indexer) newTSAliasSession() *tsAliasSession {
    return &tsAliasSession{
        srcCache:    make(map[string][]byte),
        importCache: make(map[string]map[string]string),
    }
}
```

### 6.2 懒加载

```go
// 仅在首次遇到 TypeScript 合约时加载 tsalias
func (idx *Indexer) lazyLoadTSAlias() {
    idx.tsAliasOnce.Do(func() {
        if !idx.config.EnableTypeScriptAlias {
            return
        }
        idx.loadTSAliasCollection(idx.repoPrefix, idx.rootPath)
    })
}
```

### 6.3 并行优化

```go
// 合约消歧可并行处理
func (idx *Indexer) resolveTypeScriptAliasesParallel() {
    contracts := idx.findContractNodes()
    
    var wg sync.WaitGroup
    sem := make(chan struct{}, runtime.NumCPU())
    
    for _, contract := range contracts {
        if !isTypeScriptFile(contract.FilePath) {
            continue
        }
        
        wg.Add(1)
        go func(c *basetypes.Node) {
            defer wg.Done()
            sem <- struct{}{}
            defer func() { <-sem }()
            
            session := idx.newTSAliasSession()
            idx.disambiguateContractTypes(c, session.srcCache, session.importCache)
        }(contract)
    }
    
    wg.Wait()
}
```

---

## 七、实施计划

### Phase 1：基础实现（2-3 天）

- [ ] 添加 `EnableTypeScriptAlias` 配置项
- [ ] 创建 `tsalias.go` 文件
- [ ] 实现 `loadTSAliasCollection()` 和缓存
- [ ] 实现 `tsAliasMapFor()`
- [ ] 实现 `parseTSImports()` 和 `resolveTSModulePath()`
- [ ] 在 `runPostParsePasses()` 中调用

### Phase 2：类型消歧（2-3 天）

- [ ] 实现 `resolveBareType()` 消歧逻辑
- [ ] 实现 `followReExportChain()` re-export 跟踪
- [ ] 集成到合约处理流程
- [ ] 编写单元测试

### Phase 3：优化与测试（2 天）

- [ ] 性能优化（懒加载、并行化）
- [ ] 编写集成测试
- [ ] 文档完善
- [ ] 代码审查

---

## 八、总结

### 8.1 核心价值

| 维度 | 优化前 | 优化后 |
|------|--------|--------|
| **同名类型消歧** | ❌ 无法区分 | ✅ 通过 import 精确定位 |
| **Monorepo 支持** | ❌ 别名冲突 | ✅ 按仓库隔离解析 |
| **合约精度** | ⚠️ 可能错误关联 | ✅ 100% 准确 |
| **Re-export** | ❌ 无法跟踪 | ✅ 支持 8 层链式跟踪 |

### 8.2 技术要点

1. **缓存优先**：全局缓存 Collection，避免重复扫描 tsconfig
2. **最长前缀匹配**：`@components/*` 优先于 `@/*`
3. **懒加载**：仅在需要时加载别名映射
4. **多仓库隔离**：按 `repoPrefix` 独立缓存
5. **Re-export 链**：BFS 跟踪，最大深度 8 层

### 8.3 风险点

| 风险 | 影响 | 缓解措施 |
|------|------|---------|
| tsconfig 格式错误 | 别名解析失败 | stripJSONC 容错处理 |
| 循环 re-export | 无限循环 | maxDepth=8 限制 |
| 大仓库性能 | 扫描耗时 | 缓存 + 懒加载 |
| 多 tsconfig 冲突 | 解析错误 | 最近祖先优先 |

---

**文档版本**: v1.0  
**最后更新**: 2026-06-21  
**维护者**: 开发团队  
**审批状态**: 待审批
