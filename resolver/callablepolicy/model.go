// Package callablepolicy evaluates language-specific callable constraints.
package callablepolicy

// Compatibility is the result of evaluating one candidate.
type Compatibility uint8

const (
	// Indeterminate means the available facts cannot prove compatibility or conflict.
	Indeterminate Compatibility = iota
	// Compatible means the available facts satisfy every applicable constraint.
	Compatible
	// Rejected means at least one available fact proves the candidate impossible.
	Rejected
)

// OptionalBool preserves the difference between false and an absent fact.
type OptionalBool struct {
	Value bool
	Known bool
}

// AccessBoundary describes one independently required access constraint.
type AccessBoundary struct {
	Scope            string
	Root             string
	Identity         string
	FriendIdentities []string
}

// CallableFacts contains normalized declaration facts used during filtering.
type CallableFacts struct {
	Language         string
	Visibility       string
	Owner            string
	Package          string
	Unit             string
	Module           string
	File             string
	Static           OptionalBool
	Constructor      OptionalBool
	ExplicitExport   OptionalBool
	FriendOwners     []string
	AccessBoundaries []AccessBoundary
}

// CallContext contains normalized call-site facts used during filtering.
type CallContext struct {
	Language       string
	CallerOwner    string
	CallerPackage  string
	CallerUnit     string
	CallerModule   string
	CallerFile     string
	CallerProject  string
	StaticDispatch OptionalBool
	Constructor    OptionalBool
	CallerSubtype  OptionalBool
}

// Decision describes one policy evaluation.
type Decision struct {
	Compatibility Compatibility
	Reason        string
}
