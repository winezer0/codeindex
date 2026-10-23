package calltarget

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/system"
)

// csharpCatalogReceiver independently proves a unique namespace-import catalog receiver.
func csharpCatalogReceiver(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || ctx.lexical == nil || edge == nil || edgeLanguage(edge) != basetypes.LanguageCSharp {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || ctx.lexical.csharpGlobalBoundaries[caller.ScopeID] {
		return false
	}
	name, _ := edge.Meta[basetypes.MetaLexicalName].(string)
	path, _ := edge.Meta[basetypes.MetaImportPath].(string)
	receiver, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	if name == "" || name != receiver || path == "" {
		return false
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(edge.SourceFile)}]
	if index == nil {
		return false
	}
	at := basetypes.LexicalPosition{Line: edge.Line, Column: edge.SourceCol}
	for _, node := range ctx.nodesByName[name] {
		if node.ScopeID == caller.ScopeID && node.Language == basetypes.LanguageCSharp && node.FilePath != "" && (node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface) {
			return false
		}
	}
	facts, complete := index.BindingFacts()
	if !complete {
		return false
	}
	target := basetypes.ToNodeFromID(edge.To)
	method := target.Method
	if method == "" {
		method = target.Name
	}
	decision := system.ResolveNamespaceReceiver(index, facts, system.NamespaceReceiverRequest{Language: basetypes.LanguageCSharp, Receiver: name, Method: method, Position: at})
	return decision.Resolved() && decision.Result.PackagePath == path
}
