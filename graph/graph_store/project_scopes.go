package graph_store

import "context"

// ProjectScope summarizes one codeindex project boundary without loading all nodes.
type ProjectScope struct {
	ScopeID      string
	WorkspaceID  string
	RepositoryID string
	RepoPrefix   string
	ProjectID    string
	Language     string
	NodeCount    int
}

// ContextProjectScopeReader lists project boundaries through a read transaction.
type ContextProjectScopeReader interface {
	ListProjectScopesContext(context.Context) ([]ProjectScope, error)
}
