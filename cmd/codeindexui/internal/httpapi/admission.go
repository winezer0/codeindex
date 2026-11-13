// Package httpapi defines the workbench HTTP request and response contract.
package httpapi

import "net/http"

// RequireQueries rejects requests when the workspace has no query owner.
func RequireQueries(w http.ResponseWriter, ready bool) bool {
	if !ready {
		WriteError(w, http.StatusConflict, ErrProjectNotLoaded)
	}
	return ready
}
