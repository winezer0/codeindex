// Package passes 提供 resolver2 的后处理 pass 插件。
//
// builtins_lang.go 包含 JS/TS/Python 多语言内建方法分类表。
// 供 resolveEdge 中的 applyBuiltinIfKnown 使用。
package passes

import "path/filepath"

// jsBuiltins 将常见 JS 方法名映射到其所属的内建类型。
var jsBuiltins = map[string]string{
	"push": "array", "pop": "array", "shift": "array", "unshift": "array",
	"splice": "array", "reverse": "array", "sort": "array",
	"map": "array", "filter": "array", "reduce": "array", "reduceRight": "array",
	"forEach": "array", "findIndex": "array", "some": "array", "every": "array",
	"flat": "array", "flatMap": "array", "fill": "array", "copyWithin": "array",
	"concat": "array/string", "slice": "array/string",
	"includes": "array/string", "indexOf": "array/string", "lastIndexOf": "array/string",
	"find": "array/string",
	"from": "array.static", "isArray": "array.static", "of": "array.static",
	"charAt": "string", "charCodeAt": "string", "codePointAt": "string",
	"startsWith": "string", "endsWith": "string",
	"match": "string", "matchAll": "string", "normalize": "string",
	"padStart": "string", "padEnd": "string", "repeat": "string",
	"replace": "string", "replaceAll": "string", "search": "string",
	"split": "string", "substring": "string", "substr": "string",
	"toLowerCase": "string", "toUpperCase": "string",
	"trim": "string", "trimStart": "string", "trimEnd": "string",
	"localeCompare": "string", "at": "string",
	"fromCharCode": "string.static", "fromCodePoint": "string.static",
	"toFixed": "number", "toPrecision": "number", "toExponential": "number",
	"isFinite": "number.static", "isNaN": "number.static",
	"parseInt": "number.static", "parseFloat": "number.static",
	"isInteger": "number.static", "isSafeInteger": "number.static",
}

// tsBuiltins 是 TypeScript 的内建方法表（与 JS 共用）。
var tsBuiltins = jsBuiltins

// pyBuiltins 将常见 Python 方法名映射到其所属的内建类型。
var pyBuiltins = map[string]string{
	"append": "list", "extend": "list", "insert": "list", "remove": "list",
	"pop": "list", "clear": "list", "index": "list", "count": "list",
	"sort": "list", "reverse": "list", "copy": "list",
	"keys": "dict", "values": "dict", "items": "dict",
	"get": "dict", "setdefault": "dict", "update": "dict",
	"add": "set", "discard": "set", "union": "set",
	"intersection": "set", "difference": "set",
	"startswith": "str", "endswith": "str",
	"strip": "str", "lstrip": "str", "rstrip": "str",
	"split": "str", "rsplit": "str", "partition": "str",
	"join": "str", "replace": "str",
	"lower": "str", "upper": "str", "capitalize": "str", "title": "str",
	"find": "str", "rfind": "str", "isalpha": "str", "isdigit": "str",
	"isalnum": "str", "isspace": "str",
	"format": "str", "encode": "str", "decode": "bytes",
}

// langFromFilePath 根据文件扩展名推断语言族。
func langFromFilePath(p string) string {
	switch filepath.Ext(p) {
	case ".js", ".jsx", ".mjs", ".cjs":
		return "js"
	case ".ts", ".tsx", ".mts", ".cts":
		return "ts"
	case ".py":
		return "py"
	}
	return ""
}

// classifyBuiltin 查找方法名是否属于已知的内建类型。
func classifyBuiltin(name, lang string) (category string, ok bool) {
	var m map[string]string
	switch lang {
	case "js":
		m = jsBuiltins
	case "ts":
		m = tsBuiltins
	case "py":
		m = pyBuiltins
	default:
		return "", false
	}
	if m == nil {
		return "", false
	}
	category, ok = m[name]
	return
}
