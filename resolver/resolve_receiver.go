package resolver

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

type builtinMethodSpec struct {
	pkgName string
	name    string
}

func (r *Resolver) resolveReceiverCall(ctx *ResolverContext, e *basetypes.Edge, methodName string) bool {
	receiverType := edgeReceiverType(e)
	if receiverType == "" || methodName == "" {
		return false
	}
	candidates := filterCallCandidates(ctx, e, ctx.nodesByName[methodName], languageHint(e, r.callerNode(ctx, e)))
	if candidate := receiverMatchedCandidate(ctx, candidates, receiverType); candidate != nil {
		e.To = candidate.ID
		e.Confidence = 0.93
		e.Origin = basetypes.OriginASTResolved
		return true
	}
	if spec, ok := builtinMethod(receiverType, methodName, e); ok {
		return r.resolveBuiltinMethod(e, receiverType, methodName, spec)
	}
	return false
}

func edgeReceiverType(e *basetypes.Edge) string {
	if e == nil || e.Meta == nil {
		return ""
	}
	receiverType, _ := e.Meta[basetypes.MetaReceiverType].(string)
	return simpleTypeName(receiverType)
}

func receiverMatchedCandidate(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string) *basetypes.Node {
	for _, c := range candidates {
		if c == nil || c.Kind != basetypes.KindMethod {
			continue
		}
		if receiverTypeMatches(ctx, c.TypeName, receiverType) {
			return c
		}
	}
	return nil
}

func receiverTypeMatches(ctx *ResolverContext, candidateType string, receiverType string) bool {
	candidateType = simpleTypeName(candidateType)
	receiverType = simpleTypeName(receiverType)
	if candidateType == "" || receiverType == "" {
		return false
	}
	if candidateType == receiverType {
		return true
	}
	return receiverHasAncestor(ctx, receiverType, candidateType, map[string]bool{})
}

func receiverHasAncestor(ctx *ResolverContext, receiverType, candidateType string, seen map[string]bool) bool {
	if ctx == nil || seen[receiverType] {
		return false
	}
	seen[receiverType] = true
	for parent := range ctx.typeParents[receiverType] {
		if parent == candidateType || receiverHasAncestor(ctx, parent, candidateType, seen) {
			return true
		}
	}
	return false
}

func builtinMethod(receiverType string, methodName string, e *basetypes.Edge) (builtinMethodSpec, bool) {
	language := edgeLanguage(e)
	symbol := receiverType + "." + methodName
	if !builtin.IsBuiltin(language, symbol) {
		return builtinMethodSpec{}, false
	}
	if pkgName := builtinReceiverPkgName(receiverType, language); pkgName != "" {
		return builtinMethodSpec{pkgName: pkgName, name: symbol}, true
	}
	return builtinMethodSpec{pkgName: receiverType, name: symbol}, true
}

func builtinReceiverPkgName(receiverType string, language string) string {
	if receiverType == "Runtime" && (language == basetypes.LanguageJava || language == basetypes.LanguageKotlin) {
		return "java.lang.Runtime"
	}
	return ""
}

func (r *Resolver) resolveBuiltinMethod(e *basetypes.Edge, receiverType string, methodName string, spec builtinMethodSpec) bool {
	language := edgeLanguage(e)
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindBuiltin,
		Name:       spec.name,
		PkgName:    spec.pkgName,
		TypeName:   receiverType,
		Method:     methodName,
		Language:   language,
		IsResolved: true,
	}
	nodeID := toNode.ToNodeID()
	if r.graph.GetNode(nodeID) == nil {
		r.graph.AddNode(&basetypes.Node{
			ID:       nodeID,
			Kind:     basetypes.KindBuiltin,
			Name:     spec.name,
			PkgName:  spec.pkgName,
			TypeName: receiverType,
			Language: language,
			Meta: syntheticNodeMeta(basetypes.SourceStd, map[string]any{
				basetypes.MetaBuiltin: true,
			}),
		})
	}
	e.To = nodeID
	e.Confidence = 0.9
	e.Origin = basetypes.OriginASTResolved
	return true
}

// resolveUnmatchedReceiverCall 为无法绑定到本地类型或 builtin 的接收者调用生成弱 synthetic 目标。
func (r *Resolver) resolveUnmatchedReceiverCall(e *basetypes.Edge, tn basetypes.ToNode, methodName string) bool {
	receiverType := edgeReceiverType(e)
	if receiverType == "" || methodName == "" {
		return false
	}
	pkgName := tn.PkgName
	if pkgName == "" || pkgName == "*" {
		pkgName = receiverType
	}
	language := tn.Language
	if language == "" {
		language = resolverCallerLanguage(r.graph, e.From)
	}
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       methodName,
		TypeName:   receiverType,
		Method:     methodName,
		PkgName:    pkgName,
		Language:   language,
		ArgCount:   tn.ArgCount,
		IsResolved: true,
	}
	nodeID := toNode.ToNodeID()
	if r.graph.GetNode(nodeID) == nil {
		r.graph.AddNode(&basetypes.Node{
			ID:       nodeID,
			Kind:     basetypes.KindMethod,
			Name:     methodName,
			TypeName: receiverType,
			PkgName:  pkgName,
			Language: language,
			Meta: syntheticNodeMeta(basetypes.SourceUnknown, map[string]any{
				basetypes.MetaSynthetic: true,
			}),
		})
	}
	e.To = nodeID
	e.Source = basetypes.SourceUnknown
	e.Confidence = 0.55
	e.Origin = basetypes.OriginASTInferred
	return true
}

func edgeLanguage(e *basetypes.Edge) string {
	if e == nil {
		return ""
	}
	tn := basetypes.ParseUnifiedNodeID(e.To)
	if tn.Language != "" {
		return tn.Language
	}
	return ""
}

func simpleTypeName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if idx := strings.LastIndex(name, "."); idx >= 0 {
		name = name[idx+1:]
	}
	return strings.TrimSpace(name)
}
