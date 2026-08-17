package toolscontract

// QueryEnvironment describes the query backend and optional read capabilities.
type QueryEnvironment struct {
	Backend      string
	Capabilities map[string]bool
}
