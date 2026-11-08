package toolscontract

import "context"

// ProjectCatalogRequest selects persisted project boundaries from the leased snapshot.
type ProjectCatalogRequest struct {
	Scope                    ScopeFilter `json:"scope,omitempty"`
	ExpectedSnapshotIdentity string      `json:"expected_snapshot_identity,omitempty"`
}

// IndexedProject describes one canonical persisted scope, excluding query overlays.
type IndexedProject struct {
	WorkspaceID string   `json:"workspace_id"`
	RepoPrefix  string   `json:"repo_prefix"`
	ScopeID     string   `json:"scope_id"`
	ProjectID   string   `json:"project_id"`
	NodeCount   int      `json:"node_count"`
	FileCount   int      `json:"file_count"`
	Languages   []string `json:"languages"`
}

// ProjectCatalogResult binds persisted project counts to the active query snapshot.
type ProjectCatalogResult struct {
	SnapshotIdentity string           `json:"snapshot_identity"`
	Projects         []IndexedProject `json:"projects"`
}

// ProjectCatalogService exposes project boundaries without requiring storage readers.
type ProjectCatalogService interface {
	QueryProjects(context.Context, ProjectCatalogRequest) (ProjectCatalogResult, error)
}
