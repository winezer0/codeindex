// Package severity defines the shared audit severity levels and their ordering.
package severity

// Level is the canonical severity stored in rules and audit findings.
type Level string

const (
	Critical Level = "critical"
	High     Level = "high"
	Medium   Level = "medium"
	Low      Level = "low"
	Info     Level = "info"
)

// Levels returns the canonical levels in descending risk order.
func Levels() []Level {
	return []Level{Critical, High, Medium, Low, Info}
}

// Rank returns a zero-based risk rank, or false for an unknown level.
func Rank(level Level) (int, bool) {
	switch level {
	case Critical:
		return 0, true
	case High:
		return 1, true
	case Medium:
		return 2, true
	case Low:
		return 3, true
	case Info:
		return 4, true
	default:
		return 0, false
	}
}
