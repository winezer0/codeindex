package entrypoints

import (
	"slices"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

const runtimeNodePrefix = "framework-runtime:"

func addEntryPoint(input Input, target *basetypes.Node, kind string) bool {
	if input.Result == nil || target == nil || kind == "" {
		return false
	}
	if target.Meta == nil {
		target.Meta = map[string]any{}
	}

	kinds := metaKinds(target.Meta[MetaEntryKinds])
	alreadyMarked := hasKind(kinds, kind)
	if !alreadyMarked {
		target.Meta[MetaEntryKinds] = append(kinds, kind)
	}
	if target.ID != "" {
		runtime := runtimeNode(input.RelPath, input.Lang, kind)
		foundRuntime := false
		for _, n := range input.Result.Nodes {
			if n != nil && n.ID == runtime.ID {
				runtime = n
				foundRuntime = true
				break
			}
		}
		if !foundRuntime {
			input.Result.AddNode(runtime)
		}
		input.Result.AddEdge(frameworkEntryEdge(runtime, target, input.RelPath, kind))
	}
	return !alreadyMarked
}

func runtimeNode(relPath, lang, kind string) *basetypes.Node {
	n := &basetypes.Node{
		Kind:     basetypes.KindEvent,
		Name:     runtimeNodePrefix + kind,
		QualName: runtimeNodePrefix + kind,
		FilePath: relPath,
		Language: lang,
		Meta: map[string]any{
			basetypes.MetaSynthetic: true,
			MetaEntryKinds:          []string{kind},
		},
	}
	n.InitID()
	return n
}

func frameworkEntryEdge(runtime, target *basetypes.Node, relPath, kind string) *basetypes.Edge {
	edge := basetypes.MakeEdge(runtime.ID, targetToNode(target), basetypes.EdgeFrameworkEntry, relPath, target.StartLine)
	edge.Origin = basetypes.OriginASTResolved
	edge.Confidence = 1
	edge.Vias = []string{basetypes.ViaFrameworkEntry}
	edge.Meta = map[string]any{MetaEntryKinds: []string{kind}}
	return edge
}

func targetToNode(n *basetypes.Node) basetypes.ToNode {
	return basetypes.ToNode{
		ID:         n.ID,
		FilePath:   n.FilePath,
		Name:       n.Name,
		NodeKind:   n.Kind,
		StartLine:  n.StartLine,
		StartCol:   n.StartCol,
		PkgName:    n.PkgName,
		TypeName:   n.TypeName,
		QualName:   n.QualName,
		Language:   n.Language,
		Ecosys:     n.Ecosys,
		ArgCount:   n.ArgCount,
		IsResolved: true,
	}
}

func metaKinds(raw any) []string {
	var out []string
	switch v := raw.(type) {
	case []string:
		out = append(out, v...)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	case string:
		if v != "" {
			out = append(out, v)
		}
	}
	return dedupeStrings(out)
}

func dedupeStrings(values []string) []string {
	out := values[:0]
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func hasKind(kinds []string, kind string) bool {
	return slices.Contains(kinds, kind)
}

func isFnOrMethod(k basetypes.NodeKind) bool {
	return k == basetypes.KindFunction || k == basetypes.KindMethod
}

func supportsLang(lang string, allowed ...string) bool {
	return slices.Contains(allowed, lang)
}

func pathSegments(relPath string) []string {
	if relPath == "." || relPath == "" {
		return nil
	}
	return strings.Split(relPath, "/")
}

func segmentIndex(segs []string, name string) int {
	for i, seg := range segs {
		if seg == name {
			return i
		}
	}
	return -1
}
