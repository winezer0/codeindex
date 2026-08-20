package graph_sqlite

import (
	"encoding/json"

	"github.com/winezer0/parser/basetypes"
)

func encodeVias(vias []string) (string, error) {
	normalized := basetypes.NormalizeVias(vias)
	if normalized == nil {
		return "[]", nil
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func decodeVias(raw string) ([]string, error) {
	if raw == "" || raw == "null" {
		return nil, nil
	}
	var vias []string
	if err := json.Unmarshal([]byte(raw), &vias); err != nil {
		return nil, err
	}
	return basetypes.NormalizeVias(vias), nil
}
