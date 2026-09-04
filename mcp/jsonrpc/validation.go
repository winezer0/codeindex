package jsonrpc

import (
	"bytes"
	"encoding/json"
	"errors"
)

func validateRequest(req request) error {
	if req.JSONRPC != "2.0" {
		return errors.New("jsonrpc must be 2.0")
	}
	if req.Method == "" {
		return errors.New("method must not be empty")
	}
	if !validRequestID(req.ID) {
		return errors.New("id must be a string or integer")
	}
	return nil
}

func validRequestID(id json.RawMessage) bool {
	id = bytes.TrimSpace(id)
	if len(id) == 0 {
		return true
	}
	switch id[0] {
	case '"':
		var value string
		return json.Unmarshal(id, &value) == nil
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return !bytes.ContainsAny(id, ".eE")
	default:
		return false
	}
}

func requestErrorID(req request) json.RawMessage {
	if !validRequestID(req.ID) {
		return nil
	}
	return req.ID
}

func initializeMessage(raw json.RawMessage) (request, bool) {
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		return request{}, false
	}
	return req, req.Method == "initialize"
}
