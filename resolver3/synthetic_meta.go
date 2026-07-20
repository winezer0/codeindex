package resolver3

import "github.com/winezer0/parser/basetypes"

func syntheticNodeMeta(source string, extra map[string]any) map[string]any {
	source = basetypes.NormalizeImportSource(source)
	meta := map[string]any{
		basetypes.MetaSynthetic: true,
		basetypes.MetaSource:    source,
	}
	for k, v := range extra {
		meta[k] = v
	}
	return meta
}
