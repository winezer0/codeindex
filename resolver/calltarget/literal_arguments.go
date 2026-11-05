package calltarget

import "github.com/winezer0/parser/basetypes"

// refreshLiteralArguments admits predeclared nil only after complete package lexical lookup.
func refreshLiteralArguments(ctx *ResolverContext, call *basetypes.Edge) bool {
	if call == nil || call.Kind != basetypes.EdgeCalls || edgeLanguage(call) != basetypes.LanguageGo || call.Meta[basetypes.MetaCallNilArguments] == nil {
		return false
	}
	proven := false
	if ctx != nil && ctx.lexical != nil {
		if caller := ctx.nodeByID[call.From]; caller != nil {
			pkg := ctx.lexical.packages[lexicalPackageIdentity(caller.ScopeID, call.SourceFile, caller.PkgName, basetypes.LanguageGo)]
			lookup := pkg.Lookup(basetypes.GoNilLiteral, basetypes.LanguageGo, basetypes.LexicalLookup{State: basetypes.LexicalAbsent})
			proven = lookup.State == basetypes.LexicalAbsent && !lookup.Dynamic && !lookup.Deferred
		}
	}
	previous, present := call.Meta[basetypes.MetaCallNilBuiltinProven]
	if proven {
		call.Meta[basetypes.MetaCallNilBuiltinProven] = true
	} else {
		delete(call.Meta, basetypes.MetaCallNilBuiltinProven)
	}
	return proven && previous != true || !proven && present
}
