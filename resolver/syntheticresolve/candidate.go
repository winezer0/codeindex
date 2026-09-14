// Package syntheticresolve materializes synthetic resolver targets without deciding edges.
package syntheticresolve

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/catalogcandidate"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// CandidateMeta returns metadata shared by synthetic candidate nodes.
func CandidateMeta() map[string]any {
	return map[string]any{basetypes.MetaSynthetic: true, basetypes.MetaExternalCall: true, basetypes.MetaCandidate: true}
}

// FunctionCandidate constructs a scoped standard-library function candidate.
func FunctionCandidate(ctx context.Context, graph graph_store.ContextGraphWriter, fallback *basetypes.Node, function stdlib.Function) (*basetypes.Node, error) {
	if ctx == nil || graph == nil || function.PackagePath == "" || function.Name == "" {
		return nil, nil
	}
	target := basetypes.ToNode{NodeKind: function.Kind, Name: function.Name, PkgName: function.PackagePath, Language: function.Language, ArgCount: function.ArgCount, IsResolved: true}
	if fallback != nil {
		target.ScopeID = fallback.ScopeID
	}
	node, err := graph_store.MaterializeExternalNode(target)
	if err != nil {
		return nil, err
	}
	node.ModuleClass = basetypes.ModuleStandardLibrary
	node.ResolutionState = basetypes.ResolutionExternal
	node.DeclarationOrigin = basetypes.DeclarationSynthetic
	node.Meta = CandidateMeta()
	registry, _ := graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx, registry, node, fallback); err != nil {
		return nil, err
	}
	node.InitNodeID()
	return node, nil
}

// MethodCandidate constructs a scoped standard-library or dependency method candidate.
func MethodCandidate(ctx context.Context, graph graph_store.ContextGraphWriter, fallback *basetypes.Node, spec catalogcandidate.Method) (*basetypes.Node, error) {
	if ctx == nil || graph == nil || spec.PackagePath == "" || spec.ReceiverType == "" || spec.Name == "" {
		return nil, nil
	}
	meta := CandidateMeta()
	if len(spec.ParamTypes) > 0 {
		meta[basetypes.MetaSignature] = spec.Name + "(" + strings.Join(spec.ParamTypes, ", ") + ")"
		meta[basetypes.MetaParamTypes] = append([]string(nil), spec.ParamTypes...)
	}
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: spec.Name, PkgName: spec.PackagePath, TypeName: spec.ReceiverType, Language: spec.Language, ArgCount: spec.ArgCount, IsResolved: true}
	if fallback != nil {
		target.ScopeID = fallback.ScopeID
	}
	node, err := graph_store.MaterializeExternalNode(target)
	if err != nil {
		return nil, err
	}
	node.ModuleClass = spec.ModuleClass
	node.ResolutionState = basetypes.ResolutionExternal
	node.DeclarationOrigin = basetypes.DeclarationSynthetic
	node.Meta = meta
	registry, _ := graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx, registry, node, fallback); err != nil {
		return nil, err
	}
	node.InitNodeID()
	return node, nil
}
