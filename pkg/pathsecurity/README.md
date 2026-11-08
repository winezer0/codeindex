# CodeIndex 路径边界

提供源码读取和规则处理共用的路径规范化与目录边界检查，不依赖 MGSAST。

- `Absolute`：获取绝对路径。
- `ResolveExisting`：解析已存在路径。
- `IsWithin`：判断候选路径是否位于指定根目录内。
- `ResolveWithin`：组合路径解析与根目录约束，保留错误。
- `IsPermissionError`：识别权限错误。

调用方负责提供根目录及业务错误上下文；本包不持有图查询会话或审计状态。
