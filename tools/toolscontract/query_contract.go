package toolscontract

const (
	// QueryContractVersion is the consumer contract version.
	QueryContractVersion = "codeindex-query-v2"
	// TruncationReasonLimit indicates that the result limit was reached.
	TruncationReasonLimit = "limit"
	// TruncationReasonMaxDepth indicates traversal depth truncation.
	TruncationReasonMaxDepth = "max_depth"
	// TruncationReasonScanBudget indicates that the scan budget was reached.
	TruncationReasonScanBudget = "scan_budget"
)
