package toolapi

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func wrap[Req any, Res any](fn func(Req) (Res, error)) Handler {
	return func(payload json.RawMessage) (any, error) {
		var req Req
		if err := decode(payload, &req); err != nil {
			return nil, err
		}
		return fn(req)
	}
}

func decode(payload json.RawMessage, out any) error {
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 {
		trimmed = []byte("{}")
	}
	if err := json.Unmarshal(trimmed, out); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	return nil
}
