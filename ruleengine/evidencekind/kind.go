// Package evidencekind defines neutral confirmation contracts shared by rules and auditors.
package evidencekind

// Kind identifies the evidence required to confirm a security finding.
type Kind string

const (
	Data     Kind = "data"
	Call     Kind = "call"
	State    Kind = "state"
	Resource Kind = "resource"
	Config   Kind = "config"
	Secret   Kind = "secret"
)

// Valid reports whether a kind is a concrete confirmation contract.
func Valid(kind Kind) bool {
	switch kind {
	case Data, Call, State, Resource, Config, Secret:
		return true
	default:
		return false
	}
}
