package resolver

import "github.com/winezer0/parser/basetypes"

// paramStyle represents the parameter count matching strategy selected by resolver per language.
type paramStyle int

const (
	// paramFixed means the call argument count must exactly match the declared parameter count.
	paramFixed paramStyle = iota
	// paramVariadicSuffix means the last parameter can receive excess arguments as variadic.
	paramVariadicSuffix
	// paramVariadicAny means the language runtime allows any number of arguments; resolver does not filter by count.
	paramVariadicAny
	// paramKeyword means the language supports keyword/dynamic arguments; resolver does not filter by count.
	paramKeyword
	// paramDefault means declared parameters are the maximum count; argument count can be fewer than declared.
	paramDefault
	// paramMixed means both default parameters and optional variadic are supported.
	paramMixed
)

// paramMatchResult represents the count matching result between call arguments and candidate declared parameters.
type paramMatchResult int

const (
	paramMatch paramMatchResult = iota
	paramMismatch
)

// languageParamStyles records the language parameter matching rules used internally by the resolver.
// These rules only affect disambiguation of same-name candidates and do not assume parser-side language metadata duties.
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

// filterCallCandidates filters obviously mismatched function/method candidates based on call argument count.
// Preserves candidates when argument count information is missing at the call site or declaration site
// to avoid over-pruning.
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

// callArgCount reads the argument count at the call site from the call edge or unresolved ToNode.
// Returns ok=false when there is no reliable count information at the call site.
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

// declParamCount reads the declared parameter count from the candidate node's ArgCount or EdgeParamOf inbound edge count.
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

// matchCallArity determines whether the call argument count can match the candidate declaration per language rules.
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

// minArity checks whether the call argument count meets the minimum required parameter count.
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

// isCallableCandidate checks whether the node is a callable candidate.
func isCallableCandidate(n *basetypes.Node) bool {
	return n.Kind == basetypes.KindFunction || n.Kind == basetypes.KindMethod
}

// isVariadicNode reads the cross-language variadic flag from the candidate node's Meta.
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

// languageHint prefers the caller's language, falling back to the ToNode language when missing.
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
