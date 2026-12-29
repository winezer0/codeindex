package calltarget

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/parser/basetypes"
)

// legacyFactoryReceiverRequest freezes the former receiver selection independently of the indexed path.
func legacyFactoryReceiverRequest(r *Resolver, ctx *ResolverContext, call *basetypes.Edge, method string) callresolution.FactoryReceiverRequest {
	if r == nil || ctx == nil || call == nil || method == "" {
		return callresolution.FactoryReceiverRequest{}
	}
	caller := ctx.nodeByID[call.From]
	if caller == nil {
		return callresolution.FactoryReceiverRequest{}
	}
	bindings := make(map[*basetypes.Edge]struct{})
	for _, owner := range ctx.inEdgesByNode[caller.ID] {
		if owner == nil || owner.Kind != basetypes.EdgeMemberOf {
			continue
		}
		local := ctx.nodeByID[owner.From]
		if !receiverLocalInCall(local, call) || !receiverNameMatches(local, edgeReceiverName(call)) {
			continue
		}
		for _, binding := range ctx.inEdgesByNode[local.ID] {
			if isPriorReturnsTo(binding, call) {
				bindings[binding] = struct{}{}
			}
		}
	}
	if len(bindings) == 0 {
		for _, binding := range ctx.edges {
			if isFactoryBindingForReceiver(ctx, binding, call, edgeReceiverName(call)) {
				bindings[binding] = struct{}{}
			}
		}
	}
	field := ""
	if len(bindings) == 0 {
		bindings, field = fieldFactoryBindings(ctx, call)
	}
	return callresolution.FactoryReceiverRequest{FieldName: field, Bindings: factoryBindingFacts(r, ctx, bindings),
		MethodName: method, CallArity: receiverCallArgCount(call), Catalog: factoryCatalogAdapter{}}
}

type factoryRequestFixtureData struct {
	ctx                   *ResolverContext
	call, binding         *basetypes.Edge
	caller, local, callee *basetypes.Node
}

// factoryRequestFixture makes a direct gzip factory binding with complete callable identity.
func factoryRequestFixture() factoryRequestFixtureData {
	caller := &basetypes.Node{Kind: basetypes.KindFunction, Name: "read", FilePath: "source.go", Language: basetypes.LanguageGo}
	local := &basetypes.Node{Kind: basetypes.KindLocal, Name: "reader", FilePath: "source.go", Language: basetypes.LanguageGo, StartLine: 2}
	callee := &basetypes.Node{Kind: basetypes.KindFunction, Name: "NewReader", PkgName: "compress/gzip", Language: basetypes.LanguageGo}
	for _, node := range []*basetypes.Node{caller, local, callee} {
		node.InitNodeID()
	}
	call := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, SourceFile: "source.go", Line: 10, Origin: basetypes.OriginTextMatched,
		To:   (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Close", Language: basetypes.LanguageGo}).ToNodeID(),
		Meta: map[string]any{basetypes.MetaReceiver: " reader "}, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0))}
	binding := &basetypes.Edge{From: callee.ID, To: (basetypes.ToNode{ID: local.ID, IsResolved: true}).ToNodeID(),
		Kind: basetypes.EdgeReturnsTo, SourceFile: "source.go", Line: 2, Origin: basetypes.OriginASTResolved, Meta: map[string]any{}}
	ctx := &ResolverContext{edges: []*basetypes.Edge{binding}, nodeByID: map[string]*basetypes.Node{caller.ID: caller, local.ID: local, callee.ID: callee},
		inEdgesByNode: map[string][]*basetypes.Edge{local.ID: {binding}}, callsBySite: make(map[callsiteKey][]*basetypes.Edge)}
	return factoryRequestFixtureData{ctx: ctx, call: call, binding: binding, caller: caller, local: local, callee: callee}
}

// indexFactoryRequestReturns constructs test buckets without caching any endpoint or decision facts.
func indexFactoryRequestReturns(ctx *ResolverContext) {
	ctx.returnsToByFile = make(map[string][]*basetypes.Edge)
	for _, edge := range ctx.edges {
		if edge != nil && edge.Kind == basetypes.EdgeReturnsTo {
			ctx.returnsToByFile[edge.SourceFile] = append(ctx.returnsToByFile[edge.SourceFile], edge)
		}
	}
}

// factoryRequestJSON sorts only a copied fact slice, preserving complete fields and duplicate facts.
func factoryRequestJSON(t testing.TB, request callresolution.FactoryReceiverRequest) string {
	t.Helper()
	request.Bindings = append([]callresolution.FactoryBindingFact(nil), request.Bindings...)
	key := func(fact callresolution.FactoryBindingFact) string {
		payload, err := json.Marshal(fact)
		require.NoError(t, err)
		return string(payload)
	}
	sort.Slice(request.Bindings, func(i, j int) bool { return key(request.Bindings[i]) < key(request.Bindings[j]) })
	payload, err := json.Marshal(request)
	require.NoError(t, err)
	return string(payload)
}

// compareFactoryRequests checks the complete old and new facts and their downstream catalog decision.
func compareFactoryRequests(t testing.TB, r *Resolver, fixture factoryRequestFixtureData, method string) callresolution.FactoryReceiverRequest {
	t.Helper()
	want := legacyFactoryReceiverRequest(r, fixture.ctx, fixture.call, method)
	got := r.factoryReceiverRequest(fixture.ctx, fixture.call, method)
	require.Equal(t, factoryRequestJSON(t, want), factoryRequestJSON(t, got))
	require.IsType(t, want.Catalog, got.Catalog)
	require.Equal(t, callresolution.InferFactoryReceiver(want), callresolution.InferFactoryReceiver(got))
	return got
}

// TestFactoryReceiverRequestSelection preserves path, scope, owner precedence, and field fallback boundaries.
func TestFactoryReceiverRequestSelection(t *testing.T) {
	for _, name := range []string{"fallback", "owner priority", "field fallback", "raw slash mismatch", "raw case mismatch", "raw space mismatch", "empty file", "same line", "later binding", "unknown line", "empty receiver", "nonlocal empty receiver", "scope mismatch", "unresolved local", "duplicate pointer", "duplicate facts"} {
		t.Run(name, func(t *testing.T) {
			fixture := factoryRequestFixture()
			count, field := 1, ""
			switch name {
			case "owner priority":
				owner := &basetypes.Edge{From: fixture.local.ID, To: (basetypes.ToNode{ID: fixture.caller.ID, IsResolved: true}).ToNodeID(), Kind: basetypes.EdgeMemberOf, Origin: basetypes.OriginASTResolved}
				fixture.ctx.inEdgesByNode[fixture.caller.ID] = []*basetypes.Edge{nil, owner}
				fixture.binding.SourceFile = "foreign.go"
			case "field fallback":
				fixture.call.Meta[basetypes.MetaReceiver] = "response.Content"
				read := &basetypes.Node{ID: "field-read", ScopeID: fixture.local.ScopeID, Meta: map[string]any{
					basetypes.MetaValueAccess: basetypes.ValueAccessRead, basetypes.MetaCallerCallable: fixture.call.From,
					basetypes.MetaMemoryLocation: fixture.local.ID, basetypes.MetaFieldPath: "Content"}}
				fixture.local.Meta = map[string]any{basetypes.MetaCallerCallable: fixture.call.From}
				fixture.ctx.nodeByID[read.ID] = read
				fixture.call.Meta[basetypes.MetaCallReceiverValues] = []string{read.ID}
				field = "Content"
			case "raw slash mismatch":
				fixture.call.SourceFile, fixture.binding.SourceFile, count = `src\source.go`, "src/source.go", 0
			case "raw case mismatch":
				fixture.call.SourceFile, count = "SOURCE.go", 0
			case "raw space mismatch":
				fixture.call.SourceFile, count = " source.go ", 0
			case "empty file":
				fixture.call.SourceFile, fixture.binding.SourceFile = "", ""
			case "same line":
				fixture.binding.Line = fixture.call.Line
			case "later binding":
				fixture.binding.Line, count = fixture.call.Line+1, 0
			case "unknown line":
				fixture.call.Line, fixture.binding.Line = 0, 100
			case "empty receiver":
				delete(fixture.call.Meta, basetypes.MetaReceiver)
			case "nonlocal empty receiver":
				delete(fixture.call.Meta, basetypes.MetaReceiver)
				fixture.local.Kind, count = basetypes.KindFunction, 0
			case "scope mismatch":
				fixture.local.ScopeID, fixture.caller.ScopeID, count = "other", "caller", 0
			case "unresolved local":
				delete(fixture.ctx.nodeByID, fixture.local.ID)
				fixture.binding.To = (basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "reader"}).ToNodeID()
			case "duplicate pointer":
				fixture.ctx.edges = append(fixture.ctx.edges, fixture.binding, nil)
			case "duplicate facts":
				duplicate := *fixture.binding
				fixture.ctx.edges = append(fixture.ctx.edges, &duplicate)
				count = 2
			}
			for _, indexed := range []bool{false, true} {
				if indexed {
					indexFactoryRequestReturns(fixture.ctx)
				}
				got := compareFactoryRequests(t, &Resolver{}, fixture, "Close")
				require.Len(t, got.Bindings, count)
				require.Equal(t, field, got.FieldName)
			}
		})
	}
}

// TestFactoryReceiverRequestGuards preserves all early exits and distinguishes a missing index from an empty one.
func TestFactoryReceiverRequestGuards(t *testing.T) {
	for _, name := range []string{"resolver", "context", "call", "method", "caller"} {
		t.Run(name, func(t *testing.T) {
			fixture, resolver, method := factoryRequestFixture(), &Resolver{}, "Close"
			switch name {
			case "resolver":
				resolver = nil
			case "context":
				fixture.ctx = nil
			case "call":
				fixture.call = nil
			case "method":
				method = ""
			case "caller":
				delete(fixture.ctx.nodeByID, fixture.caller.ID)
			}
			require.Equal(t, callresolution.FactoryReceiverRequest{}, compareFactoryRequests(t, resolver, fixture, method))
		})
	}
	fixture := factoryRequestFixture()
	require.Len(t, compareFactoryRequests(t, &Resolver{}, fixture, "Close").Bindings, 1)
	fixture.ctx.returnsToByFile = make(map[string][]*basetypes.Edge)
	require.Empty(t, (&Resolver{}).factoryReceiverRequest(fixture.ctx, fixture.call, "Close").Bindings)
}

// TestFactoryReceiverRequestDifferential compares seeded graphs containing raw-path variants and mixed edge kinds.
func TestFactoryReceiverRequestDifferential(t *testing.T) {
	random := rand.New(rand.NewSource(17))
	files := []string{"source.go", "", `src\source.go`, "src/source.go", "SOURCE.go", " source.go "}
	kinds := []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo}
	for range 64 {
		fixture := factoryRequestFixture()
		fixture.call.SourceFile = files[random.Intn(len(files))]
		fixture.ctx.edges = []*basetypes.Edge{fixture.binding, nil}
		for i := range 48 {
			binding := *fixture.binding
			binding.SourceFile, binding.Kind, binding.Line = files[random.Intn(len(files))], kinds[random.Intn(len(kinds))], random.Intn(20)
			binding.Meta = map[string]any{basetypes.MetaCallResultAwaited: i%2 == 0, basetypes.MetaCallResultSucceeded: i%3 == 0, basetypes.MetaReturnPosition: i % 3}
			if i%4 == 0 {
				binding.To = (basetypes.ToNode{NodeKind: basetypes.KindVariable, Name: "other"}).ToNodeID()
			}
			fixture.ctx.edges = append(fixture.ctx.edges, &binding)
		}
		random.Shuffle(len(fixture.ctx.edges), func(i, j int) {
			fixture.ctx.edges[i], fixture.ctx.edges[j] = fixture.ctx.edges[j], fixture.ctx.edges[i]
		})
		indexFactoryRequestReturns(fixture.ctx)
		compareFactoryRequests(t, &Resolver{}, fixture, "Close")
		fixture.call.Meta[basetypes.MetaReceiver] = ""
		compareFactoryRequests(t, &Resolver{}, fixture, "Close")
	}
}

// TestFactoryReceiverRequestObservesMutations reads the current endpoint, node, arity, and result metadata through bucket pointers.
func TestFactoryReceiverRequestObservesMutations(t *testing.T) {
	fixture := factoryRequestFixture()
	indexFactoryRequestReturns(fixture.ctx)
	resolver := &Resolver{}
	initial := compareFactoryRequests(t, resolver, fixture, "Close")
	require.Equal(t, callresolution.FactoryReceiverResult{ReceiverType: "Reader", PackagePath: "compress/gzip"}, callresolution.InferFactoryReceiver(initial))
	other := *fixture.callee
	other.ID, other.Name, other.PkgName = "", "get", "requests"
	other.Language, other.ArgCount = basetypes.LanguagePython, basetypes.ArityPtr(basetypes.ExactArity(1))
	other.InitNodeID()
	fixture.ctx.nodeByID[other.ID], fixture.binding.From = &other, other.ID
	// Actual invocation arity belongs to the return binding, independently of the shared declaration.
	fixture.binding.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(1))
	fixture.binding.Meta[basetypes.MetaCallResultAwaited] = true
	fixture.binding.Meta[basetypes.MetaCallResultSucceeded] = true
	fixture.binding.Meta[basetypes.MetaReturnPosition] = 2
	changed := compareFactoryRequests(t, resolver, fixture, "json")
	require.Equal(t, "get", changed.Bindings[0].Callee.Name)
	require.True(t, changed.Bindings[0].Awaited)
	require.True(t, changed.Bindings[0].Succeeded)
	require.Equal(t, 2, changed.Bindings[0].ReturnPosition)
	require.Equal(t, other.ArgCount, changed.Bindings[0].Callee.ArgCount)
	local := *fixture.local
	local.ID, local.FilePath = "", "updated.go"
	local.InitNodeID()
	fixture.ctx.nodeByID[local.ID], fixture.binding.To = &local, (basetypes.ToNode{ID: local.ID, IsResolved: true}).ToNodeID()
	require.Equal(t, local.ID, compareFactoryRequests(t, resolver, fixture, "json").Bindings[0].Identity)
	local.Name = "other"
	require.Empty(t, compareFactoryRequests(t, resolver, fixture, "json").Bindings)
	local.Name, fixture.binding.Line = "reader", 11
	require.Empty(t, compareFactoryRequests(t, resolver, fixture, "json").Bindings)
	fixture.binding.Line = 3
	require.Len(t, compareFactoryRequests(t, resolver, fixture, "json").Bindings, 1)
}

// TestFactoryReceiverRequestFieldReferenceUpdates retains current owned-reference selection after buckets are built.
func TestFactoryReceiverRequestFieldReferenceUpdates(t *testing.T) {
	fixture := factoryRequestFixture()
	fixture.call.Meta[basetypes.MetaReceiver] = "response.Content"
	fixture.local.Meta = map[string]any{basetypes.MetaCallerCallable: fixture.call.From}
	read := &basetypes.Node{ID: "field-read", Meta: map[string]any{basetypes.MetaValueAccess: basetypes.ValueAccessRead,
		basetypes.MetaCallerCallable: fixture.call.From, basetypes.MetaMemoryLocation: fixture.local.ID, basetypes.MetaFieldPath: "Content"}}
	fixture.ctx.nodeByID[read.ID] = read
	fixture.call.Meta[basetypes.MetaCallReceiverValues] = []string{read.ID}
	reference := &basetypes.Node{FilePath: fixture.call.SourceFile, StartLine: 2, EndLine: 2, StartCol: 1, EndCol: 20,
		Meta: map[string]any{basetypes.MetaCallerCallable: fixture.call.From}}
	fixture.ctx.referencesByObject = map[string][]*basetypes.Node{fixture.local.ID: {reference}}
	fixture.ctx.inEdgesByNode[fixture.local.ID] = nil
	for i, name := range []string{"first", "second"} {
		result := &basetypes.Node{Kind: basetypes.KindLocal, Name: name, FilePath: fixture.call.SourceFile, Language: basetypes.LanguageGo}
		result.InitNodeID()
		fixture.ctx.nodeByID[result.ID] = result
		binding := *fixture.binding
		binding.To, binding.SourceCol = (basetypes.ToNode{ID: result.ID, IsResolved: true}).ToNodeID(), 5
		binding.Meta = map[string]any{basetypes.MetaCallerCallable: fixture.call.From, basetypes.MetaReturnPosition: i}
		fixture.ctx.edges = append(fixture.ctx.edges, &binding)
		fixture.ctx.inEdgesByNode[result.ID] = []*basetypes.Edge{&binding}
		if i == 0 {
			reference.Meta[basetypes.MetaValueBindingTarget] = result.ID
		}
	}
	indexFactoryRequestReturns(fixture.ctx)
	first := compareFactoryRequests(t, &Resolver{}, fixture, "Close")
	require.Equal(t, "Content", first.FieldName)
	require.Len(t, first.Bindings, 1)
	second := fixture.ctx.edges[len(fixture.ctx.edges)-1]
	reference.Meta[basetypes.MetaValueBindingTarget] = second.To
	changed := compareFactoryRequests(t, &Resolver{}, fixture, "Close")
	require.Len(t, changed.Bindings, 1)
	require.Equal(t, second.To, changed.Bindings[0].Identity)
	require.NotEqual(t, first.Bindings[0].Identity, changed.Bindings[0].Identity)
	reference.Meta[basetypes.MetaCallerCallable] = "foreign"
	require.Empty(t, compareFactoryRequests(t, &Resolver{}, fixture, "Close").Bindings)
}

type factoryRequestEdgeReader struct {
	graph_store.ContextReader
	edges []*basetypes.Edge
}

// AllEdgesContext supplies exact raw identities so builder tests do not depend on storage path normalization.
func (reader factoryRequestEdgeReader) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	return append([]*basetypes.Edge(nil), reader.edges...), ctx.Err()
}

// TestFactoryReceiverRequestIndexBuildAndDedup checks actual construction, exact raw keys, order, and return membership after call dedup.
func TestFactoryReceiverRequestIndexBuildAndDedup(t *testing.T) {
	fixture := factoryRequestFixture()
	edges := []*basetypes.Edge{fixture.binding}
	for _, file := range []string{"", `src\source.go`, "src/source.go", " source.go "} {
		edge := *fixture.binding
		edge.SourceFile = file
		edges = append(edges, &edge)
	}
	first, second := *fixture.call, *fixture.call
	edges = append(edges, &first, &second)
	store := newTestStore()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{fixture.caller, fixture.local, fixture.callee}, nil))
	ctx, err := buildResolverContext(t.Context(), factoryRequestEdgeReader{ContextReader: store, edges: edges})
	require.NoError(t, err)
	require.NotNil(t, ctx.returnsToByFile)
	for _, file := range []string{"source.go", "", `src\source.go`, "src/source.go", " source.go "} {
		var expected []*basetypes.Edge
		for _, edge := range ctx.edges {
			if edge != nil && edge.Kind == basetypes.EdgeReturnsTo && edge.SourceFile == file {
				expected = append(expected, edge)
			}
		}
		require.NotEmpty(t, expected, file)
		require.Equal(t, expected, ctx.returnsToByFile[file])
		for i := range expected {
			require.Same(t, expected[i], ctx.returnsToByFile[file][i])
		}
	}
	// Use two distinct unresolved call occurrences to exercise the actual duplicate-removal branch.
	ctx.edges = append(ctx.edges, &first, &second)
	active, removed := deduplicateUnresolvedCallsites(ctx.edges)
	require.NotEmpty(t, removed)
	ctx.edges = active
	for file, bucket := range ctx.returnsToByFile {
		var expected []*basetypes.Edge
		for _, edge := range active {
			if edge != nil && edge.Kind == basetypes.EdgeReturnsTo && edge.SourceFile == file {
				expected = append(expected, edge)
			}
		}
		require.Equal(t, expected, bucket)
	}
	fixture.ctx = ctx
	compareFactoryRequests(t, &Resolver{}, fixture, "Close")
}

// BenchmarkFactoryReceiverRequest compares the complete legacy request against the scoped index with unrelated facts.
func BenchmarkFactoryReceiverRequest(b *testing.B) {
	for _, count := range []int{1024, 16384} {
		fixture := factoryRequestFixture()
		for i := range count {
			edge := *fixture.binding
			edge.SourceFile = fmt.Sprintf("other-%d.go", i%64)
			if i%2 == 0 {
				edge.Kind, edge.SourceFile = basetypes.EdgeCalls, fixture.call.SourceFile
			}
			fixture.ctx.edges = append(fixture.ctx.edges, &edge)
		}
		indexFactoryRequestReturns(fixture.ctx)
		for _, indexed := range []bool{false, true} {
			b.Run(fmt.Sprintf("edges=%d/indexed=%t", count, indexed), func(b *testing.B) {
				resolver := &Resolver{}
				b.ReportAllocs()
				for b.Loop() {
					var request callresolution.FactoryReceiverRequest
					if indexed {
						request = resolver.factoryReceiverRequest(fixture.ctx, fixture.call, "Close")
					} else {
						request = legacyFactoryReceiverRequest(resolver, fixture.ctx, fixture.call, "Close")
					}
					if len(request.Bindings) != 1 {
						b.Fatal("expected the complete matching factory binding")
					}
				}
			})
		}
	}
}
