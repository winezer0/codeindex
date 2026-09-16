# `codeindex/indexer/buildidentity`

## 职责

提供构建身份（Build Identity）接口、清单读取和按语言的身份解析，供身份内包和索引编排阶段复用。

## 不负责

本包不遍历仓库、不解析语法树、不写入 Graph Store，也不决定节点 Scope、候选证据或 ResolutionState。

## 主要类型和 API

- `Request`、`Identity`、`Resolution`、`Issue`：构建身份输入、结果和诊断 DTO。
- `Provider`、`ProviderFunc`：按请求解析构建身份的接口和函数适配器。
- `BuildAssemblyID`、`BuildCompilationModuleID`：生成稳定的构建模块身份。
- 清单和 Friend Project 相关解析 API：读取 Go、C# 等项目构建元数据。

## 输入与输出

输入是仓库根目录、项目清单和语言信息；输出是文件或项目对应的构建身份、Friend Project 和诊断。缺失清单时返回空结果或可诊断错误，具体由调用方策略决定。

## 依赖方向与数据流

本包只依赖语言和清单读取所需的基础包；`internal/identity` 向下调用本包，根包负责把 Provider 注入索引流程，不反向依赖 `indexer`。

## 测试

```text
go test ./indexer/buildidentity -count=1
```

## 限制

构建身份受项目清单完整性和当前语言规则限制；它不会执行构建系统，也不保证推导出编译器动态生成的身份。
