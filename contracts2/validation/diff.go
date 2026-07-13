package validation

import "github.com/winezer0/codeindex/contracts2/shape"

// fieldChange 描述一个字段的变更。
// Change 取值:
//   - "in_from_not_to": provider 有但 consumer 没有
//   - "in_to_not_from": consumer 有但 provider 没有
//   - "type_changed":   两边都有但类型不同
type fieldChange struct {
	Field    string
	Change   string
	FromType string
	ToType   string
}

// diffRequestFields 对比 provider 与 consumer 请求字段差异。
func diffRequestFields(provider, consumer *shape.Shape) []fieldChange {
	if provider == nil || consumer == nil {
		return nil
	}
	pReq, _ := splitShapeFields(provider)
	cReq, _ := splitShapeFields(consumer)
	return diffFieldLists(pReq, cReq)
}

// diffResponseFields 对比 provider 响应与 consumer 期望的差异。
func diffResponseFields(provider, consumer *shape.Shape) []fieldChange {
	if provider == nil || consumer == nil {
		return nil
	}
	_, pResp := splitShapeFields(provider)
	_, cResp := splitShapeFields(consumer)
	return diffFieldLists(pResp, cResp)
}

// diffFieldLists 对比两个字段列表的差异 (from=provider, to=consumer)。
// "in_from_not_to" = provider 有但 consumer 没有
// "in_to_not_from" = consumer 有但 provider 没有
// "type_changed"   = 两边都有但类型不同 (含兼容的，严重度由 classify 决定)
func diffFieldLists(from, to []shape.ShapeField) []fieldChange {
	var changes []fieldChange

	fromMap := make(map[string]shape.ShapeField, len(from))
	for _, f := range from {
		fromMap[f.Name] = f
	}

	toMap := make(map[string]shape.ShapeField, len(to))
	for _, f := range to {
		toMap[f.Name] = f
	}

	for name, ff := range fromMap {
		tf, ok := toMap[name]
		if !ok {
			changes = append(changes, fieldChange{
				Field:    name,
				Change:   "in_from_not_to",
				FromType: ff.Type,
				ToType:   "",
			})
			continue
		}
		if canonicalType(ff.Type) != canonicalType(tf.Type) {
			changes = append(changes, fieldChange{
				Field:    name,
				Change:   "type_changed",
				FromType: ff.Type,
				ToType:   tf.Type,
			})
		}
	}

	for name, tf := range toMap {
		if _, ok := fromMap[name]; !ok {
			changes = append(changes, fieldChange{
				Field:    name,
				Change:   "in_to_not_from",
				FromType: "",
				ToType:   tf.Type,
			})
		}
	}

	return changes
}
