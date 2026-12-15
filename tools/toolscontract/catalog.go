package toolscontract

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

const (
	ErrorCodeInvalidCatalogQuery = "invalid_catalog_query"
	DefaultCatalogLimit          = 100
	MaxCatalogLimit              = 5000
)

// CatalogScope restricts structured graph reads without interpreting fuzzy text as identity.
type CatalogScope struct {
	WorkspaceID string   `json:"workspace_id,omitempty"`
	RepoPrefix  string   `json:"repo_prefix,omitempty"`
	ProjectID   string   `json:"project_id,omitempty"`
	ScopeID     string   `json:"scope_id,omitempty"`
	Packages    []string `json:"packages,omitempty"`
}

// CatalogPage bounds a deterministic page and optionally pins the complete snapshot identity.
type CatalogPage struct {
	Limit                    int    `json:"limit,omitempty"`
	Offset                   int    `json:"offset,omitempty"`
	ExpectedSnapshotIdentity string `json:"expected_snapshot_identity,omitempty"`
}

// CatalogPageResult preserves continuation and the actual graph/overlay identity.
type CatalogPageResult struct {
	SnapshotIdentity string `json:"snapshot_identity"`
	Truncated        bool   `json:"truncated"`
	NextOffset       int    `json:"next_offset,omitempty"`
}

// NodeCatalogRequest selects graph nodes using structured filters and backend pagination.
type NodeCatalogRequest struct {
	CatalogScope
	CatalogPage
	// IdentityOnly selects endpoint identities; GetNodes restores full evidence under the same snapshot.
	IdentityOnly bool                 `json:"identity_only,omitempty"`
	Text         string               `json:"text,omitempty"`
	Kinds        []basetypes.NodeKind `json:"kinds,omitempty"`
	Languages    []string             `json:"languages,omitempty"`
	FilePaths    []string             `json:"file_paths,omitempty"`
	UnitIDs      []string             `json:"unit_ids,omitempty"`
}

// NodeCatalogResult returns detached evidence nodes in canonical backend order.
type NodeCatalogResult struct {
	CatalogPageResult
	Nodes []NodeInfo `json:"nodes"`
}

// NodeBatchRequest resolves exact IDs, preserving first-requested order and explicit missing IDs.
type NodeBatchRequest struct {
	IDs                      []string    `json:"ids"`
	Scope                    ScopeFilter `json:"scope,omitempty"`
	ExpectedSnapshotIdentity string      `json:"expected_snapshot_identity,omitempty"`
}

// NodeBatchResult distinguishes missing or out-of-scope IDs from a failed query.
type NodeBatchResult struct {
	SnapshotIdentity string     `json:"snapshot_identity"`
	Nodes            []NodeInfo `json:"nodes"`
	MissingIDs       []string   `json:"missing_ids,omitempty"`
}

// EdgeCatalogRequest selects snapshot relations; projected paths use the flow query API.
type EdgeCatalogRequest struct {
	CatalogScope
	CatalogPage
	Text    string               `json:"text,omitempty"`
	Kinds   []basetypes.EdgeKind `json:"kinds,omitempty"`
	FromIDs []string             `json:"from_ids,omitempty"`
	ToIDs   []string             `json:"to_ids,omitempty"`
}

// EdgeCatalogResult retains each relation's occurrence metadata and continuation.
type EdgeCatalogResult struct {
	CatalogPageResult
	Edges []EdgeInfo `json:"edges"`
}

// CatalogService exposes structured graph reads independently of backend storage APIs.
type CatalogService interface {
	QueryNodes(context.Context, NodeCatalogRequest) (NodeCatalogResult, error)
	GetNodes(context.Context, NodeBatchRequest) (NodeBatchResult, error)
	QueryEdges(context.Context, EdgeCatalogRequest) (EdgeCatalogResult, error)
}
