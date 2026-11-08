# 规则源码提取

为规则引擎提供按文件及源码范围提取文本的能力。源码行号采用项目公共的 1-based 契约。

- `Extractor`：函数源码及上下文提取接口。
- `FileExtractor` / `NewFileExtractor`：基于指定根目录的文件实现。
- `ExtractOptions` / `DefaultOptions`：提取选项与默认值。

文件访问通过 CodeIndex `pkg/pathsecurity` 检查路径边界，错误向调用方返回。本包不负责模型分析、审计编排或报告裁决。

回归测试位于 `file_extractor_test.go`。
