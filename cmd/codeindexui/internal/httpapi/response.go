package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
)

// WriteJSON adapts the shared HTTP request and response contract.
func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// WriteError adapts the shared HTTP request and response contract.
func WriteError(w http.ResponseWriter, status int, err error) {
	message := PublicErrorText(err.Error())
	if status >= http.StatusInternalServerError {
		message = "internal server error"
	}
	WriteJSON(w, status, map[string]string{"error": message})
}

// PublicErrorText removes storage and analysis implementation details from
// errors crossing the WebUI boundary while retaining actionable categories.
func PublicErrorText(message string) string {
	lower := strings.ToLower(strings.TrimSpace(message))
	if strings.Contains(lower, "incremental update failed") {
		return "incremental update failed"
	}
	if strings.Contains(lower, "rebuild required") &&
		(strings.Contains(lower, "analysis contract") || strings.Contains(lower, "sqlite schema") || strings.Contains(lower, "code index")) {
		return "code index requires rebuild"
	}
	if strings.Contains(lower, "open code index:") {
		return "code index unavailable"
	}
	if strings.Contains(lower, "scope ") && strings.Contains(lower, "not registered") {
		return "code index requires rebuild"
	}
	return message
}

// ErrorText adapts the shared HTTP request and response contract.
func ErrorText(err error) string {
	if err == nil {
		return ""
	}
	return PartialErrorText(err)
}

// PartialErrorText adapts the shared HTTP request and response contract.
func PartialErrorText(err error) string {
	if err == nil {
		return ""
	}
	message := PublicErrorText(err.Error())
	if message == err.Error() {
		return "scan completed with partial results"
	}
	return message
}

// CompactErrors adapts the shared HTTP request and response contract.
func CompactErrors(errs ...error) []string {
	var result []string
	for _, err := range errs {
		if err != nil {
			result = append(result, err.Error())
		}
	}
	return result
}
