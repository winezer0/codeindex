package model

// ContractNodeID 返回 Contract 对应的实际图节点 ID。
func ContractNodeID(c Contract) string {
	if c.NodeID != "" {
		return c.NodeID
	}
	return c.ID
}
