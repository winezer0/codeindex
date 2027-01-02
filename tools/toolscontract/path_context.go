package toolscontract

// PathContextRequest requests whole-callable source context for an existing
// flow result or for a flow query executed by the context service.
type PathContextRequest struct {
	Flow           *FlowPathResult  `json:"flow,omitempty"`
	Query          *FlowPathRequest `json:"query,omitempty"`
	SourceIDs      []string         `json:"source_ids,omitempty"`
	SinkIDs        []string         `json:"sink_ids,omitempty"`
	AllowedPaths   []string         `json:"allowed_paths,omitempty"`
	MaxCallables   int              `json:"max_callables,omitempty"`
	MaxSourceBytes int              `json:"max_source_bytes,omitempty"`
}

// CallableSource contains one complete callable and treats source as
// untrusted content for downstream model prompting.
type CallableSource struct {
	// SnapshotDigest retains the full-file version of Content before callable slicing.
	SnapshotDigest string   `json:"snapshot_digest,omitempty"`
	Callable       NodeInfo `json:"callable"`
	Content        string   `json:"content"`
	Untrusted      bool     `json:"untrusted"`
	Relations      []string `json:"relations,omitempty"`
}

// CallableOmission explains why a whole callable was not included.
type CallableOmission struct {
	NodeID string `json:"node_id"`
	Reason string `json:"reason"`
}

// PathContextResult combines path relations with complete callable sources.
type PathContextResult struct {
	Flow        FlowPathResult     `json:"flow"`
	Callables   []CallableSource   `json:"callables,omitempty"`
	Omissions   []CallableOmission `json:"omissions,omitempty"`
	SourceBytes int                `json:"source_bytes"`
	Truncated   bool               `json:"truncated"`
}
