# 数据流查询

本包通过 `graph_store.ContextQueryReader` 提供权威的数据流邻边查询，统一处理 CodeIndex 标准数据流关系及兼容的直接读取、返回关系。

调用方负责会话生命周期和结果 DTO 转换；本包只读，不写入图存储。
