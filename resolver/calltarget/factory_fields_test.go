package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestFactoryReceiverRead keeps alias inference bounded to actual uniquely assigned owned values.
func TestFactoryReceiverRead(t *testing.T) {
	for _, name := range []string{"direct", "alias", "copied alias", "assignment owner", "conflicting assignment owner", "cycle", "uncertain", "field copy", "foreign owner", "multiple assignments", "call assignment", "later write", "same line", "unknown source", "parameter"} {
		t.Run(name, func(t *testing.T) {
			call := &basetypes.Edge{From: "owner", SourceFile: "source.cs", Line: 10}
			read := &basetypes.Node{ID: "read", Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaValueAccess: basetypes.ValueAccessRead}}
			local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, FilePath: "source.cs", StartLine: 3}
			edge := &basetypes.Edge{From: "read", Kind: basetypes.EdgeValueFlow, SourceFile: "source.cs", Line: 3}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{"local": local, "read": read}, inEdgesByNode: map[string][]*basetypes.Edge{"local": {edge}}}
			value := "local"
			switch name {
			case "direct":
				value = "read"
			case "copied alias", "cycle":
				ctx.nodeByID["copy"] = &basetypes.Node{ID: "copy", Kind: basetypes.KindLocal, FilePath: "source.cs", StartLine: 4, Meta: map[string]any{basetypes.MetaCallerCallable: "owner"}}
				ctx.inEdgesByNode["copy"] = []*basetypes.Edge{{From: "local", Kind: basetypes.EdgeValueFlow, SourceFile: "source.cs", Line: 4}}
				local.Meta = map[string]any{basetypes.MetaCallerCallable: "owner"}
				value = "copy"
				if name == "cycle" {
					edge.From = "copy"
				}
			case "uncertain":
				edge.Meta = map[string]any{basetypes.MetaValueAssumption: basetypes.ValueAssumptionMayAlias}
			case "field copy":
				edge.Meta = map[string]any{basetypes.MetaFieldPath: "other"}
			case "assignment owner":
				delete(read.Meta, basetypes.MetaCallerCallable)
				edge.Meta = map[string]any{basetypes.MetaCallerCallable: "owner"}
			case "conflicting assignment owner":
				edge.Meta = map[string]any{basetypes.MetaCallerCallable: "other"}
			case "foreign owner":
				read.Meta[basetypes.MetaCallerCallable] = "other"
			case "multiple assignments":
				ctx.inEdgesByNode["local"] = append(ctx.inEdgesByNode["local"], edge)
			case "call assignment":
				ctx.inEdgesByNode["local"] = append(ctx.inEdgesByNode["local"], &basetypes.Edge{Kind: basetypes.EdgeReturnsTo})
			case "later write":
				edge.Line = 11
			case "same line":
				edge.Line = 10
			case "unknown source":
				edge.From = "missing"
			case "parameter":
				local.Kind = basetypes.KindParam
			}
			got := factoryReceiverRead(ctx, call, value)
			if name == "direct" || name == "alias" || name == "copied alias" || name == "assignment owner" {
				require.Same(t, read, got)
			} else {
				require.Nil(t, got)
			}
		})
	}
}

// TestFactoryReferenceResult rejects reassignment, foreign ownership, and ambiguous expression results.
func TestFactoryReferenceResult(t *testing.T) {
	for _, name := range []string{"valid", "later assignment", "foreign owner", "other file", "unknown column", "ambiguous", "multiline"} {
		t.Run(name, func(t *testing.T) {
			call := &basetypes.Edge{From: "owner", Line: 20}
			reference := &basetypes.Node{FilePath: "source.cs", StartLine: 3, EndLine: 3, StartCol: 5, EndCol: 40,
				Meta: map[string]any{basetypes.MetaValueBindingTarget: "response"}}
			binding := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, SourceFile: "source.cs", Line: 3, SourceCol: 11,
				Meta: map[string]any{basetypes.MetaCallerCallable: "owner"}}
			edges := []*basetypes.Edge{binding}
			switch name {
			case "later assignment":
				binding.Line = 8
			case "foreign owner":
				binding.Meta[basetypes.MetaCallerCallable] = "other"
			case "other file":
				binding.SourceFile = "other.cs"
			case "unknown column":
				binding.SourceCol = 0
			case "ambiguous":
				edges = append(edges, binding)
			case "multiline":
				reference.EndLine = 4
			}
			ctx := &ResolverContext{inEdgesByNode: map[string][]*basetypes.Edge{"response": edges}}
			got := factoryReferenceResult(ctx, reference, call)
			if name == "valid" {
				require.Same(t, binding, got)
			} else {
				require.Nil(t, got)
			}
		})
	}
}

// TestFactoryCatalogFieldIdentity requires the exact declared package, receiver, and field.
func TestFactoryCatalogFieldIdentity(t *testing.T) {
	for _, test := range []struct {
		name, pkg, receiver, field string
		found                      bool
	}{
		{"content", "System.Net.Http", "HttpResponseMessage", "Content", true},
		{"shadow package", "Local", "HttpResponseMessage", "Content", false},
		{"shadow type", "System.Net.Http", "LocalResponse", "Content", false},
		{"unknown field", "System.Net.Http", "HttpResponseMessage", "Unknown", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, found := (factoryCatalogAdapter{}).LookupField(basetypes.LanguageCSharp, test.pkg, test.receiver, test.field)
			require.Equal(t, test.found, found)
			if found {
				require.Equal(t, "HttpContent", got.ReceiverType)
				require.Equal(t, "System.Net.Http", got.PackagePath)
			}
		})
	}
}
