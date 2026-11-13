package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

const (
	maxJSONRequestBytes = 256 << 10
	webQueryTimeout     = 15 * time.Second
)

var errInvalidJSONRequest = errors.New("invalid JSON request")

// DecodeJSONBody decodes one bounded, strict JSON request body.
func DecodeJSONBody(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONRequestBytes))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil {
		return errInvalidJSONRequest
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return errInvalidJSONRequest
	}
	return nil
}

// BoundedQueryContext adapts the shared HTTP request and response contract.
func BoundedQueryContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), webQueryTimeout)
}
