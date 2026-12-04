package toolscontract

// CallLocation is a one-based source location; Column is a UTF-8 byte column.
type CallLocation struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column,omitempty"`
}

// CallTarget pairs a call occurrence with an indexed declaration.
type CallTarget struct {
	Call       CallLocation `json:"call"`
	Definition CallLocation `json:"definition"`
	Symbol     string       `json:"symbol"`
}

// CallTargetsResult contains declaration matches and lookup completeness.
type CallTargetsResult struct {
	State   string       `json:"state"`
	Targets []CallTarget `json:"targets"`
}
