package scanconfig

// Policy is a snapshot of process-local rule source selection and its optimistic revision.
// Startup defaults come from RuleConfig; UI updates are never written back to configuration.
type Policy struct {
	BuiltinEnabled bool     `json:"builtin_enabled"`
	DisabledIDs    []string `json:"disabled_ids"`
	Revision       string   `json:"revision"`
}
