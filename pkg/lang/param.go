package lang

import "github.com/winezer0/parser/basetypes"

// ParamMatchResult 描述调用方实参与被调用方形参的匹配结果。
type ParamMatchResult int

const (
	// ParamMatchExact 参数个数完全匹配。
	ParamMatchExact ParamMatchResult = iota
	// ParamMatchVariadic 调用传参 ≥ 声明参数中的固定部分（变参/默认参数兼容）。
	ParamMatchVariadic
	// ParamMatchExcess 调用传参多于声明参数（在允许范围内的偏差）。
	ParamMatchExcess
	// ParamMismatch 参数个数不匹配且不应接受。
	ParamMismatch
)

// ParamMatch 根据语言特性检查调用方实参个数与候选函数形参个数是否兼容。
//
//   - callArgs: 调用处的实参个数。≤ 0 表示未知（不进行参数检查）。
//   - declParams: 候选函数的声明参数个数。
//   - declVariadic: 候选函数是否有变参（Go `...T`, Java `T...`, Rust `...`, etc.）。
//   - lang: 语言名称，用于选取匹配策略。
func ParamMatch(callArgs, declParams int, declVariadic bool, lang string) ParamMatchResult {
	if callArgs <= 0 {
		return ParamMatchExact
	}
	t := Of(lang)
	return t.paramMatch(callArgs, declParams, declVariadic)
}

func (t Traits) paramMatch(callArgs, declParams int, declVariadic bool) ParamMatchResult {
	if callArgs <= 0 {
		return ParamMatchExact
	}

	switch t.ParamPassing {
	case ParamFixed:
		// C, Rust, Zig: 必须严格匹配。
		if callArgs == declParams {
			return ParamMatchExact
		}
		return ParamMismatch

	case ParamVariadicSuffix:
		// Go, Java: 变参时声明 ≥ 固定部分即可。
		// 固定参数个数 = declParams - 1（如果有变参）
		fixedParamCount := declParams
		if declVariadic && declParams > 0 {
			fixedParamCount = declParams - 1
		}
		if callArgs == declParams || callArgs == fixedParamCount {
			return ParamMatchExact
		}
		if declVariadic && callArgs >= fixedParamCount {
			return ParamMatchVariadic
		}
		return ParamMismatch

	case ParamDefault:
		// TS, PHP, Dart: 默认参数使声明参数成为最大值。
		if callArgs == declParams || callArgs < declParams {
			return ParamMatchExact
		}
		return ParamMismatch

	case ParamMixed:
		// C++, Kotlin, Scala, Swift, Groovy: 默认参数 + 可选变参。
		if declVariadic {
			fixedParamCount := declParams - 1
			if callArgs >= fixedParamCount {
				return ParamMatchVariadic
			}
			return ParamMismatch
		}
		if callArgs <= declParams {
			return ParamMatchExact
		}
		return ParamMismatch

	case ParamVariadicAny, ParamKeyword:
		// Python, Ruby, JavaScript: 不检查参数个数。
		return ParamMatchExact
	}

	return ParamMatchExact
}

// IsVariadic 根据语言和参数 Meta 判断候选函数是否有变参。
// 调用方负责从候选节点的 Meta 中提取相关信息。
// Meta 的键名因语言而异：
//
//	Go:       "variadic" (bool)
//	Java:     "variadic" (bool)
//	C++:      "cpp_variadic" (bool) — 见 resolver/cpp_overload.go
//	Rust:     "rust_vararg" (bool) — 宏或不安全代码中的 ...
//	TypeScript: "optional" 逐参数标记, 但整体的变参通过 rest 参数
//	Python:  Meta 中通常不标记变参（运行时确定）
func IsVariadic(meta map[string]any) bool {
	if meta == nil {
		return false
	}
	if v, ok := meta[basetypes.MetaVariadic]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	if v, ok := meta[basetypes.MetaCPPVariadic]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}
