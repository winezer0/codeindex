package identity

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestScopedSyntheticNativeTargets verifies the stored graph after a parser worker round trip.
func TestScopedSyntheticNativeTargets(t *testing.T) {
	for _, sample := range []struct {
		name        string
		kind        basetypes.EdgeKind
		target      basetypes.ToNode
		moduleClass basetypes.ModuleClass
	}{
		{"event", basetypes.EdgeEmits, basetypes.ToNode{NodeKind: basetypes.KindEvent, Name: "/health", QualName: "GET /health", Language: basetypes.LanguageGo, IsResolved: true}, basetypes.ModuleLocalProject},
		{"Rust standard library", basetypes.EdgeCalls, basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "drop", QualName: "drop", Language: basetypes.LanguageRust, IsResolved: true, SystemLayer: basetypes.SystemLayerStdlib}, basetypes.ModuleStandardLibrary},
	} {
		t.Run(sample.name, func(t *testing.T) {
			options := identityOptions(t)
			caller := identityNode("caller")
			caller.ID = caller.IdentityTarget().NativeNodeID()
			target := sample.target
			target.ID = target.NativeNodeID()
			edge := &basetypes.Edge{From: caller.ID, Kind: sample.kind, TargetModuleClass: sample.moduleClass}
			edge.SetTarget(target)
			require.Equal(t, &target, edge.SyntheticTarget)

			var buffer bytes.Buffer
			require.NoError(t, gob.NewEncoder(&buffer).Encode(edge))
			var loaded basetypes.Edge
			require.NoError(t, gob.NewDecoder(&buffer).Decode(&loaded))
			require.Equal(t, target, loaded.TargetIdentity())
			require.ErrorIs(t, graph_store.ValidateScopedPersistedEdges([]*basetypes.Edge{&loaded}), graph_store.ErrPersistedEdgeEndpoint)

			duplicate := graph_store.CloneEdge(&loaded)
			duplicate.Line = 8
			result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{caller}, Edges: []*basetypes.Edge{&loaded, duplicate}}
			_, _, err := ApplyIdentityScope(t.Context(), options, result)
			require.NoError(t, err)
			require.NoError(t, result.MaterializePersistedEndpoints())
			require.Len(t, result.Nodes, 2)
			expected := result.Nodes[1]
			require.True(t, expected.HasNativeIdentity())
			require.Equal(t, options.ScopeID, expected.ScopeID)
			require.Equal(t, target.QualName, expected.QualName)
			for _, relation := range result.Edges {
				require.Equal(t, expected.ID, relation.To)
				require.Nil(t, relation.SyntheticTarget)
			}

			store := graph_memory.New()
			require.NoError(t, store.AddBatchContext(t.Context(), result.Nodes, result.Edges))
			got, err := store.GetNodeContext(t.Context(), expected.ID)
			require.NoError(t, err)
			require.Equal(t, expected.ID, got.ID)
			require.Equal(t, expected.ScopeID, got.ScopeID)
		})
	}
}

// TestScopeRewriteRejectsChangedSyntheticFacts prevents an opaque ID from authorizing a different declaration.
func TestScopeRewriteRejectsChangedSyntheticFacts(t *testing.T) {
	options := identityOptions(t)
	caller := identityNode("caller")
	oldID := caller.ID
	target := basetypes.ToNode{NodeKind: basetypes.KindEvent, Name: "event", IsResolved: true}
	target.ID = target.NativeNodeID()
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeEmits}
	edge.SetTarget(target)
	edge.SyntheticTarget.Name = "tampered"
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{caller}, Edges: []*basetypes.Edge{edge}}
	_, _, err := ApplyIdentityScope(t.Context(), options, result)
	require.ErrorContains(t, err, "synthetic target facts disagree")
	require.Equal(t, oldID, caller.ID)
	require.ErrorContains(t, result.MaterializePersistedEndpoints(), "synthetic target facts disagree")
	require.Len(t, result.Nodes, 1)
}

// identityOptions supplies a valid scoped project without filesystem assumptions.
func identityOptions(t *testing.T) ApplyOptions {
	t.Helper()
	id, err := scope.BuildScopeID("workspace", "repository", "project")
	require.NoError(t, err)
	return ApplyOptions{WorkspaceID: "workspace", RepoPrefix: "repository", ProjectID: "project", ScopeID: id}
}

// identityNode supplies a real canonical source declaration with declaration-level boundaries.
func identityNode(name string) *basetypes.Node {
	n := &basetypes.Node{Kind: basetypes.KindFunction, Name: name, QualName: "demo." + name, FilePath: "./internal/api/handler.go", Language: basetypes.LanguageGo, StartLine: 2, StartCol: 1, EndLine: 5, EndCol: 2, AccessScopeState: basetypes.AccessScopeStateParsed}
	n.InitNodeID()
	return n
}

// TestScopeRewritePreservesReferenceOwnership exercises nodes, edges, bindings and constants together.
func TestScopeRewritePreservesReferenceOwnership(t *testing.T) {
	options := identityOptions(t)
	from, to := identityNode("caller"), identityNode("callee")
	oldFrom, oldTo := from.ID, to.ID
	from.Meta = map[string]any{basetypes.MetaContractNodeID: oldFrom, basetypes.MetaReceiver: "Runner", basetypes.MetaScopeID: "old", basetypes.MetaFrameworkTargetCallableID: oldTo}
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "pending", Language: basetypes.LanguageGo, IsResolved: false}).ToNodeID()
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{from, nil, to}, Edges: []*basetypes.Edge{nil, {From: oldFrom, To: oldTo, Kind: basetypes.EdgeCalls, SourceFile: "./internal/api/handler.go", Meta: map[string]any{basetypes.MetaCallerCallable: oldFrom}}, {From: oldFrom, To: unresolved, Kind: basetypes.EdgeCalls, SourceFile: "./internal/api/handler.go"}}, ConstValues: []*basetypes.ConstValue{nil, {NodeID: oldFrom, FilePath: "./internal/api/handler.go"}}, PendingDataflowFacts: []basetypes.DataflowFact{{SourceFile: "./internal/api/handler.go", AsyncCallbackTarget: oldTo, CallerCallable: oldFrom, CallReceiverValues: []string{oldTo, unresolved}, MemoryLocation: oldFrom, SourceKey: oldFrom, TargetID: oldTo, CallBoundaryKind: basetypes.CallBoundaryCode}, {CallerCallable: unresolved, SourceKey: unresolved, TargetID: unresolved, AsyncCallbackTarget: unresolved, CallBoundaryKind: basetypes.CallBoundaryCode}}}
	stats, issues, err := ApplyIdentityScope(t.Context(), options, result)
	require.NoError(t, err)
	require.Empty(t, issues)
	require.Equal(t, RepairStats{Nodes: 2, Edges: 2, Targets: 1, Paths: 5}, stats)
	require.Equal(t, 10, stats.Total())
	require.NotEqual(t, oldFrom, from.ID)
	require.Equal(t, options.ScopeID, from.ScopeID)
	require.Equal(t, "internal/api/handler.go", from.FilePath)
	require.Equal(t, from.ID, from.Meta[basetypes.MetaContractNodeID])
	require.Equal(t, to.ID, from.Meta[basetypes.MetaFrameworkTargetCallableID])
	require.Equal(t, "Runner", from.TypeName)
	require.NotContains(t, from.Meta, basetypes.MetaScopeID)
	require.Equal(t, from.ID, result.Edges[1].From)
	require.Equal(t, to.ID, result.Edges[1].To)
	require.Equal(t, from.ID, result.Edges[1].Meta[basetypes.MetaCallerCallable])
	require.Equal(t, options.ScopeID, result.Edges[1].Meta[basetypes.MetaScopeID])
	require.Equal(t, options.ScopeID, basetypes.ToNodeFromID(result.Edges[2].To).ScopeID)
	fact := result.PendingDataflowFacts[0]
	require.Equal(t, from.ID, fact.CallerCallable)
	require.Equal(t, to.ID, fact.AsyncCallbackTarget)
	require.Equal(t, from.ID, fact.MemoryLocation)
	require.Equal(t, from.ID, fact.SourceKey)
	require.Equal(t, to.ID, fact.TargetID)
	require.Equal(t, to.ID, fact.CallReceiverValues[0])
	require.Equal(t, options.ScopeID, basetypes.ToNodeFromID(fact.CallReceiverValues[1]).ScopeID)
	require.Equal(t, from.ID, result.ConstValues[1].NodeID)
	require.Equal(t, "internal/api/handler.go", result.ConstValues[1].FilePath)
	for _, id := range []string{result.PendingDataflowFacts[1].CallerCallable, result.PendingDataflowFacts[1].AsyncCallbackTarget, result.PendingDataflowFacts[1].SourceKey, result.PendingDataflowFacts[1].TargetID} {
		require.Equal(t, options.ScopeID, basetypes.ToNodeFromID(id).ScopeID)
	}
}

func TestScopeRewritePreservesNativeEndpointEncoding(t *testing.T) {
	options := identityOptions(t)
	from, to := identityNode("caller"), identityNode("callee")
	from.ID, to.ID = from.IdentityTarget().NativeNodeID(), to.IdentityTarget().NativeNodeID()
	oldFrom, oldTo := from.ID, to.ID
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "pending", Language: basetypes.LanguageGo}
	target.ID = target.NativeNodeID()
	resolved := &basetypes.Edge{From: oldFrom, To: oldTo, Kind: basetypes.EdgeCalls}
	unresolved := &basetypes.Edge{From: oldFrom, To: target.ID, Kind: basetypes.EdgeCalls, UnresolvedTarget: target.Clone()}
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{from, to}, Edges: []*basetypes.Edge{resolved, unresolved},
		PendingDataflowFacts: []basetypes.DataflowFact{basetypes.DataflowFactFromEdge(unresolved)}}
	repairs, _, err := ApplyIdentityScope(t.Context(), options, result)
	require.NoError(t, err)
	require.Equal(t, 1, repairs.Targets)
	require.NotEqual(t, oldFrom, from.ID)
	require.NotEqual(t, oldTo, to.ID)
	require.True(t, from.HasNativeIdentity())
	require.True(t, to.HasNativeIdentity())
	require.Equal(t, from.ID, resolved.From)
	require.Equal(t, to.ID, resolved.To)
	require.Equal(t, from.ID, unresolved.From)
	require.Equal(t, options.ScopeID, unresolved.UnresolvedTarget.ScopeID)
	require.Equal(t, unresolved.UnresolvedTarget.NativeNodeID(), unresolved.To)
	require.NotEqual(t, target.ID, unresolved.To)
	require.Equal(t, unresolved.To, result.PendingDataflowFacts[0].TargetID)
	require.Equal(t, unresolved.UnresolvedTarget, result.PendingDataflowFacts[0].UnresolvedTarget)
}

// TestPendingNativeSourceScopeRewrite keeps live edges and detached facts consistent.
func TestPendingNativeSourceScopeRewrite(t *testing.T) {
	options := identityOptions(t)
	target := identityNode("value")
	target.ID = target.IdentityTarget().NativeNodeID()
	source := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "pending", Language: basetypes.LanguageGo}
	source.ID = source.NativeNodeID()
	edge := &basetypes.Edge{From: source.ID, UnresolvedSource: source.Clone(), To: target.ID, Kind: basetypes.EdgeReturnsTo,
		Meta: map[string]any{basetypes.MetaCalleeTarget: source.ID}}
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{target}, Edges: []*basetypes.Edge{edge},
		PendingDataflowFacts: []basetypes.DataflowFact{basetypes.DataflowFactFromEdge(edge)}}
	_, _, err := ApplyIdentityScope(t.Context(), options, result)
	require.NoError(t, err)
	oldID := source.ID
	source.ScopeID = options.ScopeID
	source.ID = source.NativeNodeID()
	require.NotEqual(t, oldID, source.ID)
	require.Equal(t, source.ID, edge.From)
	require.Equal(t, source.ID, edge.Meta[basetypes.MetaCalleeTarget])
	require.Equal(t, target.ID, edge.To)

	fact := result.PendingDataflowFacts[0]
	actual, ok := fact.UnresolvedSourceInfo()
	require.True(t, ok)
	require.Equal(t, source, actual)
	require.Equal(t, source.ID, fact.CalleeTarget)
	require.Equal(t, target.ID, fact.TargetID)
}

// TestReceiverContentScopeRewrite preserves both direct and pending content references.
func TestReceiverContentScopeRewrite(t *testing.T) {
	options := identityOptions(t)
	object, content := identityNode("object"), identityNode("content")
	objectID, contentID := object.ID, content.ID
	meta := map[string]any{
		basetypes.MetaCallReceiverValues:        []string{objectID},
		basetypes.MetaCallReceiverContentValues: []string{objectID, contentID},
	}
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{object, content},
		Edges: []*basetypes.Edge{{From: objectID, To: contentID, Kind: basetypes.EdgeCalls, Meta: meta}},
		PendingDataflowFacts: []basetypes.DataflowFact{{
			SourceKey: objectID, TargetID: contentID,
			CallReceiverValues:        []string{objectID},
			CallReceiverContentValues: []string{objectID, contentID},
		}},
	}
	_, _, err := ApplyIdentityScope(t.Context(), options, result)
	require.NoError(t, err)
	require.Equal(t, []string{object.ID}, basetypes.CallReceiverValues(result.Edges[0].Meta))
	require.Equal(t, []string{object.ID, content.ID}, basetypes.CallReceiverContentValues(result.Edges[0].Meta))
	require.Equal(t, []string{object.ID}, result.PendingDataflowFacts[0].CallReceiverValues)
	require.Equal(t, []string{object.ID, content.ID}, result.PendingDataflowFacts[0].CallReceiverContentValues)
}

// TestScopedRewriteIsAtomicOnProviderFailure rejects a partial node rewrite on a later error.
func TestScopedRewriteIsAtomicOnProviderFailure(t *testing.T) {
	options := identityOptions(t)
	first, second := identityNode("first"), identityNode("second")
	original := *first
	sentinel := errors.New("controlled provider failure")
	options.BuildIdentityProvider = buildidentity.ResolutionProviderFunc(func(_ context.Context, r buildidentity.Request) (buildidentity.Resolution, error) {
		if r.FilePath == "second.go" {
			return buildidentity.Resolution{}, sentinel
		}
		return buildidentity.Resolution{}, nil
	})
	second.FilePath = "second.go"
	_, _, err := RewriteScopedNodes(t.Context(), []*basetypes.Node{first, second}, options)
	require.ErrorIs(t, err, sentinel)
	require.Equal(t, original, *first)
	_, _, err = RewriteScopedNodes(t.Context(), nil, ApplyOptions{})
	require.Error(t, err)
	_, _, err = ApplyIdentityScope(t.Context(), options, nil)
	require.NoError(t, err)
}

// TestExternalAndUnknownReferencesKeepTheirBoundary avoids rescoping external identities by guesswork.
func TestExternalAndUnknownReferencesKeepTheirBoundary(t *testing.T) {
	options := identityOptions(t)
	external := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "external", Language: basetypes.LanguageGo, IsResolved: false}).ToNodeID()
	edges := []*basetypes.Edge{{From: "unknown", To: external, Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleStandardLibrary}, {To: ""}, {To: "invalid-target"}}
	rewriteScopedEdges(edges, nil, options.RepoPrefix, options.WorkspaceID, options.ProjectID, options.ScopeID)
	require.Equal(t, external, edges[0].To)
	require.Equal(t, "unknown", edges[0].From)
	require.Empty(t, edges[1].To)
	require.Equal(t, "invalid-target", edges[2].To)
	result := &basetypes.ExtractionResult{PendingDataflowFacts: []basetypes.DataflowFact{{SourceKey: external, TargetID: external, TargetModuleClass: basetypes.ModuleStandardLibrary}}}
	_, _, err := ApplyIdentityScope(t.Context(), options, result)
	require.NoError(t, err)
	require.Equal(t, external, result.PendingDataflowFacts[0].SourceKey)
	require.Equal(t, external, result.PendingDataflowFacts[0].TargetID)
	require.False(t, dataflowFactIsExternal(nil))
	require.True(t, dataflowFactIsExternal(&basetypes.DataflowFact{ResolutionState: basetypes.ResolutionExternal}))
}

// TestBuildIdentityConflictsAndFriendGrants validates ownership before persisting explicit grants.
func TestBuildIdentityConflictsAndFriendGrants(t *testing.T) {
	options := identityOptions(t)
	request := buildidentity.Request{WorkspaceID: options.WorkspaceID, RepoPrefix: options.RepoPrefix, ProjectID: options.ProjectID}
	assembly, err := buildidentity.BuildAssemblyID(request, "App")
	require.NoError(t, err)
	compilation, err := buildidentity.BuildCompilationModuleID(request, "Main")
	require.NoError(t, err)
	friendAssembly, err := buildidentity.BuildAssemblyID(request, "Friend")
	require.NoError(t, err)
	friendCompilation, err := buildidentity.BuildCompilationModuleID(request, "Friend")
	require.NoError(t, err)
	options.BuildIdentityProvider = buildidentity.ResolutionProviderFunc(func(context.Context, buildidentity.Request) (buildidentity.Resolution, error) {
		return buildidentity.Resolution{Status: buildidentity.ResolutionResolved, Identity: buildidentity.Identity{AssemblyID: assembly, CompilationModuleID: compilation}, FriendAssemblyIDs: []string{friendAssembly}, FriendCompilationModuleIDs: []string{friendCompilation}, Issues: []buildidentity.Issue{{Status: buildidentity.ResolutionUnavailable, Message: "missing optional friend"}}}, nil
	})
	n := identityNode("method")
	n.Language = basetypes.LanguageCSharp
	n.AccessScopes = []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeAssembly, Origin: basetypes.AccessScopeOriginDeclaration}, {Scope: basetypes.AccessScopeCompilationModule, Origin: basetypes.AccessScopeOriginDeclaration}, {Scope: basetypes.AccessScopeProject, Origin: basetypes.AccessScopeOriginDeclaration}}
	options.FriendProjects = map[string][]string{options.ProjectID: {" friend ", "friend", " "}}
	_, issues, err := ApplyIdentityScope(t.Context(), options, &basetypes.ExtractionResult{Nodes: []*basetypes.Node{n}})
	require.NoError(t, err)
	require.Len(t, issues, 1)
	require.Equal(t, assembly, n.Meta[basetypes.MetaAssemblyID])
	require.Equal(t, compilation, n.Meta[basetypes.MetaCompilationID])
	seen := map[string]bool{}
	for _, boundary := range n.AccessScopes {
		for _, grant := range boundary.Grants {
			seen[grant.Identity] = true
		}
	}
	friendProject, err := scope.BuildProjectIdentity(options.WorkspaceID, options.RepoPrefix, "friend")
	require.NoError(t, err)
	require.Equal(t, map[string]bool{friendAssembly: true, friendCompilation: true, friendProject: true}, seen)
	ApplyFriendProjectAccess(n, options.FriendProjects)
	for _, boundary := range n.AccessScopes {
		if boundary.Scope == basetypes.AccessScopeProject {
			require.Len(t, boundary.Grants, 1)
		}
	}
	ApplyFriendProjectAccess(nil, options.FriendProjects)
	options.BuildIdentityProvider = buildidentity.ResolutionProviderFunc(func(context.Context, buildidentity.Request) (buildidentity.Resolution, error) {
		return buildidentity.Resolution{Status: buildidentity.ResolutionResolved, Identity: buildidentity.Identity{AssemblyID: "different-project"}}, nil
	})
	_, _, err = ApplyIdentityScope(t.Context(), options, &basetypes.ExtractionResult{Nodes: []*basetypes.Node{identityNode("rejected")}})
	require.ErrorIs(t, err, buildidentity.ErrIdentityInvalid)
	ctx := IndexContext{WorkspaceID: options.WorkspaceID, RepoPrefix: options.RepoPrefix, ProjectID: options.ProjectID, ScopeID: "wrong"}
	require.Error(t, ctx.Validate())
	require.Error(t, ctx.ApplyNode(nil))
}
