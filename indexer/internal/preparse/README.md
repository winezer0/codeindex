# preparse

## 职责

负责 Parser 前的源码变换和语言识别：BOM 清理、C# 条件编译指令空格化、Shebang 检测、契约文件识别及变换顺序控制。

## 不负责

不调用 Parser，不写入节点/边，不执行 Resolver，也不处理 Scope 规范化。

## API、输入与输出

主要 API 为 `NewPipeline`、`Pipeline.Run`、`Pipeline.EffectiveLanguage` 和 `IsContractOnlyLanguage`。输入是文件路径、源码字节、语言检测器和可选日志器；输出是变换后的源码或规范化语言名。

## 依赖与数据流

`indexer` 组合语言检测器并调用本包；本包只依赖 Parser 的语言检测接口和日志基础设施，不依赖 `indexer` 根包。流程为：文件读取 → `Run` → `EffectiveLanguage` → Parser/Contract Scanner。

## 测试

```text
go test ./indexer/internal/preparse -count=1
```

## 限制

BOM 处理只移除文件开头标记；C# 指令仅空格化条件编译行，不判断构建配置。未知扩展名的 Shebang 读取最多 512 字节；语言支持取决于注入的 Registry。
