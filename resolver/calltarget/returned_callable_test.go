package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

type returnedCallableFixture struct {
	ctx      *ResolverContext
	call     *basetypes.Edge
	binding  basetypes.LexicalBindingFact
	producer *basetypes.Edge
}

// newReturnedCallableFixture creates exact source ownership without a name-based lookup.
func newReturnedCallableFixture() returnedCallableFixture {
	ready := basetypes.LexicalPosition{Line: 1, Column: 1}
	caller := &basetypes.Node{ID: "caller", ScopeID: "scope", Language: basetypes.LanguageGo}
	local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, Name: "selected", FilePath: "flow.go",
		ScopeID: "scope", Language: basetypes.LanguageGo, StartLine: 1, StartCol: 1, EndLine: 1, EndCol: 9}
	closure := &basetypes.Node{ID: "closure", Kind: basetypes.KindClosure}
	producer := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "factory", To: local.ID, SourceFile: "flow.go", Line: 2, SourceCol: 1,
		Meta: map[string]any{basetypes.MetaCallerCallable: caller.ID, basetypes.MetaReturnsToCall: true, basetypes.MetaCallSiteID: "creator", basetypes.MetaOccurrenceID: "creator:0"}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller, local.ID: local, closure.ID: closure},
		inEdgesByNode: map[string][]*basetypes.Edge{
			caller.ID: {{Kind: basetypes.EdgeMemberOf, From: local.ID, To: caller.ID}},
			local.ID:  {producer},
			"factory": {{Kind: basetypes.EdgeValueFlow, From: closure.ID, To: "factory"}},
		}}
	return returnedCallableFixture{ctx: ctx, producer: producer,
		call:    &basetypes.Edge{From: caller.ID, SourceFile: "flow.go", Line: 3, SourceCol: 1},
		binding: basetypes.LexicalBindingFact{Name: local.Name, Declaration: ready, InitializedAt: &ready}}
}

// TestReturnedCallableBoundaries rejects stale bindings, foreign owners and competing returns.
func TestReturnedCallableBoundaries(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*returnedCallableFixture)
		want   string
	}{
		{"actual literal", func(f *returnedCallableFixture) {}, "closure"},
		{"missing caller", func(f *returnedCallableFixture) { delete(f.ctx.nodeByID, "caller") }, ""},
		{"uninitialized", func(f *returnedCallableFixture) { f.binding.InitializedAt = nil }, ""},
		{"rewritten", func(f *returnedCallableFixture) { f.binding.Events = make([]basetypes.LexicalBindingEvent, 2) }, ""},
		{"literal uses existing authority", func(f *returnedCallableFixture) { f.binding.CallableDeclaration = f.binding.InitializedAt }, ""},
		{"foreign scope", func(f *returnedCallableFixture) { f.ctx.nodeByID["local"].ScopeID = "other" }, ""},
		{"foreign file", func(f *returnedCallableFixture) { f.ctx.nodeByID["local"].FilePath = "other.go" }, ""},
		{"foreign language", func(f *returnedCallableFixture) { f.ctx.nodeByID["local"].Language = basetypes.LanguageRust }, ""},
		{"different declaration", func(f *returnedCallableFixture) { f.binding.Declaration.Line = 8 }, ""},
		{"different name", func(f *returnedCallableFixture) { f.binding.Name = "other" }, ""},
		{"not a local", func(f *returnedCallableFixture) { f.ctx.nodeByID["local"].Kind = basetypes.KindParam }, ""},
		{"not owned", func(f *returnedCallableFixture) { f.ctx.inEdgesByNode["caller"][0].Kind = basetypes.EdgeReferences }, ""},
		{"missing result", func(f *returnedCallableFixture) { delete(f.ctx.inEdgesByNode, "local") }, ""},
		{"later producer", func(f *returnedCallableFixture) { f.producer.Line = 4 }, ""},
		{"same-line later producer", func(f *returnedCallableFixture) { f.producer.Line = 3; f.producer.SourceCol = 2 }, ""},
		{"unknown coordinates", func(f *returnedCallableFixture) { f.producer.SourceCol = 0 }, ""},
		{"foreign result owner", func(f *returnedCallableFixture) { f.producer.Meta[basetypes.MetaCallerCallable] = "other" }, ""},
		{"unowned result", func(f *returnedCallableFixture) { delete(f.producer.Meta, basetypes.MetaReturnsToCall) }, ""},
		{"different slot", func(f *returnedCallableFixture) { f.producer.Meta[basetypes.MetaReturnPosition] = 1 }, ""},
		{"missing executable", func(f *returnedCallableFixture) { delete(f.ctx.nodeByID, "closure") }, ""},
		{"scalar result", func(f *returnedCallableFixture) { f.ctx.nodeByID["closure"].Kind = basetypes.KindParam }, ""},
		{"method result", func(f *returnedCallableFixture) { f.ctx.nodeByID["closure"].Kind = basetypes.KindMethod }, "closure"},
		{"duplicate identity", func(f *returnedCallableFixture) {
			f.ctx.inEdgesByNode["factory"] = append(f.ctx.inEdgesByNode["factory"], f.ctx.inEdgesByNode["factory"][0])
		}, "closure"},
		{"competing executable", func(f *returnedCallableFixture) {
			f.ctx.nodeByID["other"] = &basetypes.Node{ID: "other", Kind: basetypes.KindClosure}
			f.ctx.inEdgesByNode["factory"] = append(f.ctx.inEdgesByNode["factory"], &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: "other"})
		}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newReturnedCallableFixture()
			test.change(&fixture)
			actual := returnedCallableInitializer(fixture.ctx, fixture.call, fixture.binding)
			if test.want == "" {
				require.Nil(t, actual)
				return
			}
			require.NotNil(t, actual)
			require.Equal(t, test.want, actual.ID)
		})
	}
}

// TestReturnedCallableCurrentFactory follows the actual supplying invocation while its result source is pending.
func TestReturnedCallableCurrentFactory(t *testing.T) {
	for _, unresolved := range []bool{false, true} {
		t.Run(map[bool]string{false: "current factory", true: "unresolved factory"}[unresolved], func(t *testing.T) {
			fixture := newReturnedCallableFixture()
			factory := &basetypes.Node{ID: (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "current", IsResolved: true}).ToNodeID()}
			fixture.ctx.nodeByID[factory.ID] = factory
			fixture.ctx.inEdgesByNode[factory.ID] = fixture.ctx.inEdgesByNode["factory"]
			target := factory.ID
			if unresolved {
				target = (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "unknown"}).ToNodeID()
			}
			call := &basetypes.Edge{Kind: basetypes.EdgeCalls, From: fixture.call.From, To: target, SourceFile: fixture.producer.SourceFile,
				Line: fixture.producer.Line, SourceCol: fixture.producer.SourceCol, Meta: map[string]any{basetypes.MetaCallSiteID: "creator", basetypes.MetaOccurrenceID: "creator:0"}}
			fixture.ctx.callsBySite = buildCallsiteIndex([]*basetypes.Edge{call})
			actual := returnedCallableInitializer(fixture.ctx, fixture.call, fixture.binding)
			if unresolved {
				require.Nil(t, actual)
			} else {
				require.NotNil(t, actual)
				require.Equal(t, "closure", actual.ID)
				require.Equal(t, factory.ID, basetypes.CallableCreatorFromEdge(fixture.call).Callee)
			}
		})
	}
}
