package resolver3

import "github.com/winezer0/parser/basetypes"

// paramStyle 表示 resolver 按语言选择的参数数量匹配策略。
type paramStyle int

const (
	// paramFixed 表示调用实参数量必须与声明形参数量完全一致。
	paramFixed paramStyle = iota
	// paramVariadicSuffix 表示最后一个形参可作为变参接收多余实参。
	paramVariadicSuffix
	// paramVariadicAny 表示语言运行时允许任意数量实参，resolver 不按数量过滤。
	paramVariadicAny
	// paramKeyword 表示语言支持关键字/动态参数，resolver 不按数量过滤。
	paramKeyword
	// paramDefault 表示声明形参是最大数量，实参数量可少于声明数量。
	paramDefault
	// paramMixed 表示同时支持默认参数和可选变参。
	paramMixed
)

// paramMatchResult 表示调用实参与候选声明形参的数量匹配结果。
type paramMatchResult int

const (
	paramMatch paramMatchResult = iota
	paramMismatch
)

// languageParamStyles 记录 resolver 内部使用的语言参数匹配规则。
// 这些规则只影响同名候选排歧，不承担 parser 侧语言元数据职责。
var languageParamStyles = map[string]paramStyle{
	basetypes.LanguageC:          paramFixed,
	basetypes.LanguageRust:       paramFixed,
	"zig":                        paramFixed,
	basetypes.LanguageGo:         paramVariadicSuffix,
	basetypes.LanguageJava:       paramVariadicSuffix,
	basetypes.LanguageJavaScript: paramVariadicAny,
	basetypes.LanguagePython:     paramKeyword,
	basetypes.LanguageRuby:       paramVariadicAny,
	basetypes.LanguageTypeScript: paramDefault,
	basetypes.LanguagePHP:        paramDefault,
	basetypes.LanguageDart:       paramDefault,
	basetypes.LanguageCpp:        paramMixed,
	basetypes.LanguageCSharp:     paramMixed,
	basetypes.LanguageKotlin:     paramMixed,
	basetypes.LanguageScala:      paramMixed,
	basetypes.LanguageSwift:      paramMixed,
	"groovy":                     paramMixed,
}

// filterCallCandidates 根据调用实参数量过滤明显不匹配的函数/方法候选。
// 当调用处或声明处缺少参数数量信息时保留候选，避免过度裁剪。
func filterCallCandidates(ctx *ResolverContext, e *basetypes.Edge, candidates []*basetypes.Node, lang string) []*basetypes.Node {
	callArgs, ok := callArgCount(e)
	if !ok || e.Kind != basetypes.EdgeCalls || len(candidates) == 0 {
		return candidates
	}
	out := make([]*basetypes.Node, 0, len(candidates))
	for _, c := range candidates {
		if c == nil || !isCallableCandidate(c) {
			out = append(out, c)
			continue
		}
		declParams, hasDecl := declParamCount(ctx, c)
		if !hasDecl {
			out = append(out, c)
			continue
		}
		candidateLang := lang
		if candidateLang == "" {
			candidateLang = c.Language
		}
		if matchCallArity(callArgs, declParams, isVariadicNode(c), candidateLang) == paramMatch {
			out = append(out, c)
		}
	}
	return out
}

// callArgCount 从调用边或未解析 ToNode 中读取调用处实参数量。
// 返回 ok=false 表示调用处没有可靠数量信息。
func callArgCount(e *basetypes.Edge) (int, bool) {
	if e == nil {
		return 0, false
	}
	if e.ArgCount != nil {
		return *e.ArgCount, *e.ArgCount >= 0
	}
	tn := basetypes.ParseUnifiedNodeID(e.To)
	if tn.ArgCount == nil {
		return 0, false
	}
	return *tn.ArgCount, *tn.ArgCount >= 0
}

// declParamCount 从候选节点 ArgCount 或 EdgeParamOf 入边计数中读取声明形参数量。
func declParamCount(ctx *ResolverContext, n *basetypes.Node) (int, bool) {
	if n == nil {
		return 0, false
	}
	if n.ArgCount != nil {
		return *n.ArgCount, *n.ArgCount >= 0
	}
	if ctx == nil {
		return 0, false
	}
	count, ok := ctx.paramCountsByNode[n.ID]
	return count, ok
}

// matchCallArity 按语言规则判断调用实参数量是否可匹配候选声明。
func matchCallArity(callArgs, declParams int, declVariadic bool, lang string) paramMatchResult {
	style, ok := languageParamStyles[lang]
	if !ok {
		style = paramFixed
	}
	switch style {
	case paramFixed:
		return exactArity(callArgs, declParams)
	case paramVariadicSuffix:
		return suffixVariadicArity(callArgs, declParams, declVariadic)
	case paramDefault:
		return maxArity(callArgs, declParams)
	case paramMixed:
		if declVariadic {
			return minArity(callArgs, declParams-1)
		}
		return maxArity(callArgs, declParams)
	case paramVariadicAny, paramKeyword:
		return paramMatch
	default:
		return paramMatch
	}
}

func exactArity(callArgs, declParams int) paramMatchResult {
	if callArgs == declParams {
		return paramMatch
	}
	return paramMismatch
}

func maxArity(callArgs, declParams int) paramMatchResult {
	if callArgs <= declParams {
		return paramMatch
	}
	return paramMismatch
}

// minArity 判断调用实参数量是否达到最小必需参数数量。
func minArity(callArgs, minArgs int) paramMatchResult {
	if minArgs < 0 {
		minArgs = 0
	}
	if callArgs >= minArgs {
		return paramMatch
	}
	return paramMismatch
}

func suffixVariadicArity(callArgs, declParams int, declVariadic bool) paramMatchResult {
	if !declVariadic {
		return exactArity(callArgs, declParams)
	}
	return minArity(callArgs, declParams-1)
}

// isCallableCandidate 判断节点是否为可调用候选。
func isCallableCandidate(n *basetypes.Node) bool {
	return n.Kind == basetypes.KindFunction || n.Kind == basetypes.KindMethod
}

// isVariadicNode 从候选节点 Meta 中读取跨语言变参标记。
func isVariadicNode(n *basetypes.Node) bool {
	if n == nil || n.Meta == nil {
		return false
	}
	for _, key := range []string{basetypes.MetaVariadic, basetypes.MetaCPPVariadic} {
		if value, ok := n.Meta[key].(bool); ok && value {
			return true
		}
	}
	return false
}

// languageHint 优先使用调用者语言，缺失时回退到 ToNode 语言。
func languageHint(e *basetypes.Edge, caller *basetypes.Node) string {
	if caller != nil && caller.Language != "" {
		return caller.Language
	}
	if e == nil {
		return ""
	}
	tn := basetypes.ParseUnifiedNodeID(e.To)
	return tn.Language
}
