package validation

import "strings"

// primitiveCategories 将跨语言的基元类型归一到统一分类。
var primitiveCategories = map[string]string{
	// string
	"str": "string", "string": "string", "String": "string",
	"text": "string", "varchar": "string", "char": "string",
	// bool
	"bool": "bool", "boolean": "bool", "Boolean": "bool",
	// int
	"int": "int", "int8": "int", "int16": "int", "int32": "int",
	"int64": "int", "uint": "int", "uint8": "int", "uint16": "int",
	"uint32": "int", "uint64": "int", "uintptr": "int", "rune": "int",
	"byte": "int",
	// float
	"float": "float", "float32": "float", "float64": "float",
	"double": "float", "decimal": "float", "float3264": "float",
	// any
	"any": "any", "interface{}": "any", "object": "any",
	"dynamic": "any", "anytype": "any",
	// time
	"time.Time": "time", "datetime": "time", "date": "time",
	"timestamp": "time", "Time": "time",
	// duration
	"duration": "duration", "TimeSpan": "duration",
	// bytes
	"bytes": "bytes", "[]byte": "bytes", "binary": "bytes", "Blob": "bytes",
	// uuid
	"uuid": "uuid", "GUID": "uuid",
}

// primitiveCategory 将跨语言的基元类型归一到统一分类。
// 同类别内的类型变化不是 breaking change（如 int→int64）。
// 非基元类型返回空字符串。
func primitiveCategory(t string) string {
	if cat, ok := primitiveCategories[t]; ok {
		return cat
	}
	return ""
}

// canonicalType 规范化类型表达式。
// 去包前缀、去 nullable 标记（? 前缀）、去容器（[]、Array< >、List< >）。
func canonicalType(t string) string {
	t = strings.TrimSpace(t)
	t = strings.TrimPrefix(t, "?")
	t = strings.TrimPrefix(t, "*")

	for {
		if strings.HasPrefix(t, "[]") {
			t = t[2:]
			continue
		}
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			t = strings.TrimSuffix(strings.TrimPrefix(t, "["), "]")
			continue
		}
		break
	}

	t = stripGenericPrefix(t, "Array<")
	t = stripGenericPrefix(t, "List<")
	t = stripGenericPrefix(t, "Slice<")
	t = stripGenericPrefix(t, "Vec<")
	t = stripGenericPrefix(t, "array<")

	if idx := strings.LastIndex(t, "."); idx >= 0 {
		t = t[idx+1:]
	}

	return strings.TrimSpace(t)
}

// stripGenericPrefix 去除泛型容器前缀和后缀。
func stripGenericPrefix(t, prefix string) string {
	if strings.HasPrefix(t, prefix) && strings.HasSuffix(t, ">") {
		t = strings.TrimSuffix(t[len(prefix):], ">")
	}
	return t
}

// canAssign 判断 from 类型是否可以赋值给 to 类型（方向感知）。
// 返回 true 表示兼容，false 表示不兼容（可能的 breaking change）。
func canAssign(to, from string) bool {
	canonicalTo := canonicalType(to)
	canonicalFrom := canonicalType(from)

	if canonicalTo == canonicalFrom {
		return true
	}

	catTo := primitiveCategory(canonicalTo)
	catFrom := primitiveCategory(canonicalFrom)

	if catTo != "" && catFrom != "" && catTo == catFrom {
		return true
	}

	if catTo == "any" {
		return true
	}

	if catFrom == "any" {
		return true
	}

	return false
}
