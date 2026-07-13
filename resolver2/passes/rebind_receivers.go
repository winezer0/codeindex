package passes

import (
	"iter"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// ResolveMethodCallRebindPass 是 Go 方法接收者重绑定解析器的命名包装。
// Name() 返回 "rebind-go-method-receivers"。
var ResolveMethodCallRebindPass core.Resolver = core.NewNamedResolver(
	"rebind-go-method-receivers",
	core.ResolverFunc(ResolveMethodCallRebind),
)

// ResolveMethodCallRebind fixes Go EdgeMemberOf edges whose target is a phantom
// <methodfile>::TypeName ID — the artefact of the Go extractor building the
// receiver-type endpoint from the method's own file rather than the file the type
// is actually declared in. Returns the count of edges rebinded.
func ResolveMethodCallRebind(g graph_store.Store) int {
	type pkgKey struct{ pkg, name string }
	typesIdx := make(map[pkgKey]string)
	for _, kind := range []basetypes.NodeKind{basetypes.KindType, basetypes.KindInterface} {
		for n := range nodesByKindLang(g, kind, "go") {
			if n.Name == "" || n.FilePath == "" {
				continue
			}
			k := pkgKey{filepath.Dir(n.FilePath), n.Name}
			if existing, ok := typesIdx[k]; ok && existing != n.ID {
				typesIdx[k] = ""
				continue
			}
			typesIdx[k] = n.ID
		}
	}
	if len(typesIdx) == 0 {
		return 0
	}
	var memberOf []*basetypes.Edge
	ids := make(map[string]struct{})
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		memberOf = append(memberOf, e)
		if e.From != "" {
			ids[e.From] = struct{}{}
		}
		if e.To != "" {
			ids[e.To] = struct{}{}
		}
	}
	if len(memberOf) == 0 {
		return 0
	}
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	nodes := g.GetNodesByIDs(idList)

	var batch []graph_store.EdgeReindex
	for _, e := range memberOf {
		method := nodes[e.From]
		if method == nil || method.Language != "go" || method.Kind != basetypes.KindMethod {
			continue
		}
		if n := nodes[e.To]; n != nil && (n.Kind == basetypes.KindType || n.Kind == basetypes.KindInterface) {
			continue
		}
		toStr := e.To
		i := strings.LastIndex(toStr, "::")
		if i <= 0 {
			continue
		}
		file := toStr[:i]
		typeName := toStr[i+2:]
		if file == "" || typeName == "" {
			continue
		}
		canonicalID, ok := typesIdx[pkgKey{filepath.Dir(file), typeName}]
		if !ok || canonicalID == "" || canonicalID == toStr {
			continue
		}
		oldTo := toStr
		e.To = canonicalID
		batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return len(batch)
}

// nodesByKindLang yields nodes of the given kind AND language, delegating to
// the store's NodesByKindLang when available, else filtering NodesByKind in Go.
func nodesByKindLang(g graph_store.Store, kind basetypes.NodeKind, lang string) iter.Seq[*basetypes.Node] {
	if nl, ok := g.(interface {
		NodesByKindLang(basetypes.NodeKind, string) iter.Seq[*basetypes.Node]
	}); ok {
		return nl.NodesByKindLang(kind, lang)
	}
	return func(yield func(*basetypes.Node) bool) {
		for n := range g.NodesByKind(kind) {
			if n != nil && n.Language == lang {
				if !yield(n) {
					return
				}
			}
		}
	}
}
