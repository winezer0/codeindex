package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// ToNodeEdgeKinds adapts the shared HTTP request and response contract.
func ToNodeEdgeKinds(values []string) []basetypes.EdgeKind {
	result := make([]basetypes.EdgeKind, 0, len(values))
	for _, value := range values {
		result = append(result, basetypes.EdgeKind(value))
	}
	return result
}

// BoundedInt adapts the shared HTTP request and response contract.
func BoundedInt(value string, fallback, minimum, maximum int) int {
	if value == "" {
		return fallback
	}
	var parsed int
	if _, err := fmt.Sscanf(value, "%d", &parsed); err != nil || parsed < minimum || parsed > maximum {
		return fallback
	}
	return parsed
}

// GraphNoKind defines the shared HTTP contract.
const GraphNoKind = "__codeindex_no_kind__"

// HasQuery adapts the shared HTTP request and response contract.
func HasQuery(r *http.Request, key string) bool {
	_, ok := r.URL.Query()[key]
	return ok
}

// SelectedGraphKinds adapts the shared HTTP request and response contract.
func SelectedGraphKinds(r *http.Request, key string) []string {
	if !HasQuery(r, key) {
		return nil
	}
	values := Split(r, key)
	if len(values) == 0 {
		return []string{GraphNoKind}
	}
	return values
}

// QueryBool adapts the shared HTTP request and response contract.
func QueryBool(r *http.Request, key string) bool {
	value, err := strconv.ParseBool(r.URL.Query().Get(key))
	return err == nil && value
}

// Split adapts the shared HTTP request and response contract.
func Split(r *http.Request, key string) []string {
	value := r.URL.Query().Get(key)
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

// Scope adapts the shared HTTP request and response contract.
func Scope(r *http.Request) toolscontract.ScopeFilter {
	return toolscontract.ScopeFilter{
		WorkspaceID: r.URL.Query().Get("workspace_id"),
		RepoPrefix:  r.URL.Query().Get("repo_prefix"),
		ProjectID:   r.URL.Query().Get("project_id"),
		ScopeID:     r.URL.Query().Get("scope_id"),
	}
}

// Limit adapts the shared HTTP request and response contract.
func Limit(r *http.Request) int {
	value, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if value < 1 || value > 1000 {
		return 100
	}
	return value
}

// Depth adapts the shared HTTP request and response contract.
func Depth(r *http.Request) int {
	value, _ := strconv.Atoi(r.URL.Query().Get("depth"))
	if value < 1 || value > 12 {
		return 4
	}
	return value
}

// QueryInt adapts the shared HTTP request and response contract.
func QueryInt(r *http.Request, key string, fallback, minimum, maximum int) int {
	value, _ := strconv.Atoi(r.URL.Query().Get(key))
	if value < minimum || value > maximum {
		return fallback
	}
	return value
}

// SymbolScope retains all HTTP scope dimensions in the public node query.
func SymbolScope(r *http.Request) toolscontract.ScopeFilter {
	scope := Scope(r)
	return toolscontract.ScopeFilter{WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix,
		ProjectID: scope.ProjectID, ScopeID: scope.ScopeID, Language: scope.Language}
}
