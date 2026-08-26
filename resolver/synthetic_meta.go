package resolver

import "github.com/winezer0/parser/basetypes"

func syntheticNodeMeta(extra map[string]any) map[string]any {
	meta := map[string]any{
		basetypes.MetaSynthetic: true,
	}
	for k, v := range extra {
		meta[k] = v
	}
	return meta
}
