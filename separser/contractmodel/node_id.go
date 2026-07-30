package contractmodel

// ContractNodeID returns the actual graph node ID corresponding to the Contract.
func ContractNodeID(c Contract) string {
	if c.NodeID != "" {
		return c.NodeID
	}
	return c.ID
}
