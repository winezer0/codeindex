package contract

const (
	// QueryContractVersion 是规则中立查询结果的消费契约版本。
	QueryContractVersion = "codeindex-query-v1"
	// TruncationReasonLimit 表示结果数量达到上限。
	TruncationReasonLimit = "limit"
	// TruncationReasonMaxDepth 表示存在超过最大深度的可遍历证据。
	TruncationReasonMaxDepth = "max_depth"
	// TruncationReasonScanBudget 表示实际检查的邻接边达到扫描预算。
	TruncationReasonScanBudget = "scan_budget"
)
