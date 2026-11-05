package indexer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/indexer/internal/identity"
	"github.com/winezer0/parser/basetypes"
)

func TestRewriteScopedNodesIsAtomicOnProviderFailure(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "service.csproj"), []byte(`<Project />`), 0o644))
	expected := errors.New("identity failed")
	calls := 0
	idx := &Indexer{repoPrefix: "repo", workspaceID: "workspace", config: IndexConfig{BuildIdentityProvider: buildidentity.ProviderFunc(func(_ context.Context, request buildidentity.Request) (buildidentity.Identity, error) {
		calls++
		if calls == 2 {
			return buildidentity.Identity{}, expected
		}
		assemblyID, err := buildidentity.BuildAssemblyID(request, "service")
		return buildidentity.Identity{AssemblyID: assemblyID}, err
	})}}
	idx.Phase0PreScan(root)
	nodes := []*basetypes.Node{
		{Kind: basetypes.KindFunction, Name: "First", FilePath: `src\first.cs`, Language: basetypes.LanguageCSharp},
		{Kind: basetypes.KindFunction, Name: "Second", FilePath: `src\second.cs`, Language: basetypes.LanguageCSharp},
	}
	firstBefore := *nodes[0]
	secondBefore := *nodes[1]
	projectID := idx.projectIDForRelPath("src/first.cs")
	scopeID, err := idx.scopeIDForProject(projectID)
	require.NoError(t, err)
	_, _, err = identity.RewriteScopedNodes(context.Background(), nodes, identity.ApplyOptions{RepoPrefix: idx.repoPrefix, WorkspaceID: idx.workspaceID, ProjectID: projectID, ScopeID: scopeID, RepositoryRoot: idx.rootPath, ProjectRoot: idx.projectRootForID(projectID), BuildIdentityProvider: idx.config.BuildIdentityProvider, FriendProjects: idx.config.FriendProjects})
	require.ErrorIs(t, err, expected)
	require.Equal(t, firstBefore, *nodes[0])
	require.Equal(t, secondBefore, *nodes[1])
}

func TestRewriteScopedNodesPreservesNodesForManifestIssue(t *testing.T) {
	root := t.TempDir()
	idx := &Indexer{repoPrefix: "repo", workspaceID: "workspace", config: IndexConfig{BuildIdentityProvider: buildidentity.ResolutionProviderFunc(func(context.Context, buildidentity.Request) (buildidentity.Resolution, error) {
		return buildidentity.Resolution{Status: buildidentity.ResolutionInvalid, Message: "invalid manifest"}, nil
	})}}
	idx.Phase0PreScan(root)
	node := &basetypes.Node{Name: "Service", Kind: basetypes.KindType, Language: basetypes.LanguageCSharp, FilePath: "Service.cs"}
	oldID := node.InitNodeID()
	projectID := idx.projectIDForRelPath("Service.cs")
	scopeID, err := idx.scopeIDForProject(projectID)
	require.NoError(t, err)
	idMap, issues, err := identity.RewriteScopedNodes(context.Background(), []*basetypes.Node{node}, identity.ApplyOptions{RepoPrefix: idx.repoPrefix, WorkspaceID: idx.workspaceID, ProjectID: projectID, ScopeID: scopeID, RepositoryRoot: idx.rootPath, ProjectRoot: idx.projectRootForID(projectID), BuildIdentityProvider: idx.config.BuildIdentityProvider, FriendProjects: idx.config.FriendProjects})
	require.NoError(t, err)
	require.Equal(t, node.ID, idMap[oldID])
	require.Equal(t, scopeID, node.ScopeID)
	require.Len(t, issues, 1)
	require.Equal(t, buildidentity.ResolutionInvalid, issues[0].Status)
}

func TestApplyIdentityScope_RewritesLocalIdentifiers(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, "services", "order")
	require.NoError(t, os.MkdirAll(projectDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte("module example/order\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "main.go"), []byte("package order\n"), 0o644))
	node := &basetypes.Node{
		Kind:      basetypes.KindFunction,
		Name:      "Run",
		QualName:  "order.Run",
		FilePath:  "services/order/main.go",
		StartLine: 3,
		StartCol:  1,
		Language:  basetypes.LanguageGo,
	}
	oldID := node.InitNodeID()
	callerWithoutQualName := *node
	callerWithoutQualName.QualName = ""
	callerWithoutQualName.ArgCount = nil
	callerWithoutQualName.InitNodeID()
	unresolvedID := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "Missing",
		IsResolved: false,
	}.ToNodeID()
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{node},
		Edges: []*basetypes.Edge{
			{From: oldID, To: oldID, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCallerCallable: callerWithoutQualName.ID}},
			{From: oldID, To: unresolvedID, Kind: basetypes.EdgeCalls},
		},
		PendingDataflowFacts: []basetypes.DataflowFact{{SourceKey: unresolvedID, TargetID: oldID, CallerCallable: callerWithoutQualName.ID, CallReceiverValues: []string{oldID}, AsyncCallbackTarget: callerWithoutQualName.ID}},
		ConstValues:          []*basetypes.ConstValue{{NodeID: oldID, FilePath: node.FilePath, Value: "value"}},
	}
	idx := &Indexer{repoPrefix: "platform-repo", workspaceID: "workspace-a"}
	idx.Phase0PreScan(root)
	_, _, err := identity.ApplyIdentityScope(context.Background(), identity.ApplyOptions{RepoPrefix: idx.repoPrefix, WorkspaceID: idx.workspaceID, ProjectID: idx.projectIDForRelPath("services/order/main.go"), ScopeID: testScopeID(t, idx, "services/order/main.go"), RepositoryRoot: root, ProjectRoot: idx.projectRootForID(idx.projectIDForRelPath("services/order/main.go")), BuildIdentityProvider: idx.config.BuildIdentityProvider, FriendProjects: idx.config.FriendProjects}, result)
	require.NoError(t, err)
	parsedNode := basetypes.ToNodeFromID(node.ID)
	require.NotEmpty(t, parsedNode.ScopeID)
	require.NotEqual(t, oldID, node.ID)
	require.Equal(t, node.ID, result.Edges[0].From)
	require.Equal(t, node.ID, result.Edges[0].To)
	require.Equal(t, node.ID, result.Edges[0].Meta[basetypes.MetaCallerCallable])
	require.Equal(t, node.ID, result.PendingDataflowFacts[0].CallerCallable)
	require.Equal(t, []string{node.ID}, result.PendingDataflowFacts[0].CallReceiverValues)
	require.Equal(t, result.PendingDataflowFacts[0].CallerCallable, result.PendingDataflowFacts[0].AsyncCallbackTarget)
	require.Equal(t, node.ID, result.ConstValues[0].NodeID)
	parsedUnresolved := basetypes.ToNodeFromID(result.Edges[1].To)
	require.False(t, parsedUnresolved.IsResolved)
	require.Equal(t, parsedNode.ScopeID, parsedUnresolved.ScopeID)
}
func TestApplyIdentityScope_DoesNotRewriteExternalTarget(t *testing.T) {
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go", StartLine: 1}
	oldID := node.InitNodeID()
	externalID := basetypes.ToNode{NodeKind: basetypes.KindModule, Name: "lodash", PkgName: "lodash", IsResolved: true}.ToNodeID()
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{node},
		Edges: []*basetypes.Edge{{From: oldID, To: externalID, Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleDependency}},
	}
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example/repo\n"), 0o644))
	idx := &Indexer{repoPrefix: "repo-a", workspaceID: "workspace-a"}
	idx.Phase0PreScan(root)
	_, _, err := identity.ApplyIdentityScope(context.Background(), identity.ApplyOptions{RepoPrefix: idx.repoPrefix, WorkspaceID: idx.workspaceID, ProjectID: idx.projectIDForRelPath("main.go"), ScopeID: testScopeID(t, idx, "main.go"), RepositoryRoot: root, ProjectRoot: idx.projectRootForID(idx.projectIDForRelPath("main.go")), BuildIdentityProvider: idx.config.BuildIdentityProvider, FriendProjects: idx.config.FriendProjects}, result)
	require.NoError(t, err)
	require.Equal(t, externalID, result.Edges[0].To)
}
func TestApplyIdentityScopeNormalizesMismatchedLocalScope(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, "services", "order")
	require.NoError(t, os.MkdirAll(projectDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte("module example/order\n"), 0o644))
	node := &basetypes.Node{
		Kind:        basetypes.KindFunction,
		Name:        "Run",
		FilePath:    "services/order/main.go",
		StartLine:   3,
		Language:    basetypes.LanguageGo,
		ProjectID:   "wrong-project",
		WorkspaceID: "wrong-workspace",
		RepoPrefix:  "wrong-repo",
		Meta: map[string]any{
			basetypes.MetaProjectID:   "wrong-project",
			basetypes.MetaWorkspaceID: "wrong-workspace",
			basetypes.MetaRepoPrefix:  "wrong-repo",
		},
	}
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{node}}
	idx := &Indexer{repoPrefix: "platform-repo", workspaceID: "workspace-a"}
	idx.Phase0PreScan(root)
	_, _, err := identity.ApplyIdentityScope(context.Background(), identity.ApplyOptions{RepoPrefix: idx.repoPrefix, WorkspaceID: idx.workspaceID, ProjectID: idx.projectIDForRelPath(node.FilePath), ScopeID: testScopeID(t, idx, node.FilePath), RepositoryRoot: root, ProjectRoot: idx.projectRootForID(idx.projectIDForRelPath(node.FilePath)), BuildIdentityProvider: idx.config.BuildIdentityProvider, FriendProjects: idx.config.FriendProjects}, result)
	require.NoError(t, err)
	parsed := basetypes.ToNodeFromID(node.ID)
	require.Equal(t, "services/order", node.ProjectID)
	require.Equal(t, node.ScopeID, parsed.ScopeID)
	require.Equal(t, "platform-repo|.", node.RepoPrefix)
	require.Equal(t, "workspace-a", node.WorkspaceID)
	require.NotContains(t, node.Meta, basetypes.MetaRepoPrefix)
	require.NotContains(t, node.Meta, basetypes.MetaWorkspaceID)
	require.NotContains(t, node.Meta, basetypes.MetaProjectID)
}
func TestApplyIdentityScopeCanonicalizesMethodNodeName(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example/repo\n"), 0o644))
	methodID := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "", Method: "Run", FilePath: "main.go",
		TypeName: "Worker", Language: basetypes.LanguageGo, IsResolved: true,
	}.ToNodeID()
	node := &basetypes.Node{ID: methodID, Kind: basetypes.KindMethod, Name: "Run", FilePath: "main.go", TypeName: "Worker", Language: basetypes.LanguageGo}
	idx := &Indexer{repoPrefix: "repo", workspaceID: "workspace"}
	idx.Phase0PreScan(root)
	_, _, err := identity.ApplyIdentityScope(context.Background(), identity.ApplyOptions{RepoPrefix: idx.repoPrefix, WorkspaceID: idx.workspaceID, ProjectID: idx.projectIDForRelPath("main.go"), ScopeID: testScopeID(t, idx, "main.go"), RepositoryRoot: root, ProjectRoot: idx.projectRootForID(idx.projectIDForRelPath("main.go")), BuildIdentityProvider: idx.config.BuildIdentityProvider, FriendProjects: idx.config.FriendProjects}, &basetypes.ExtractionResult{Nodes: []*basetypes.Node{node}})
	require.NoError(t, err)
	parsed := basetypes.ToNodeFromID(node.ID)
	require.Empty(t, parsed.Method)
	require.Equal(t, "Run", parsed.Name)
	require.Equal(t, node.ScopeID, parsed.ScopeID)
}
func TestApplyIdentityScopeNormalizesPathSeparators(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example/repo\n"), 0o644))
	idx := &Indexer{repoPrefix: "repo", workspaceID: "workspace"}
	idx.Phase0PreScan(root)
	result := &basetypes.ExtractionResult{
		Nodes:       []*basetypes.Node{{Kind: basetypes.KindFunction, Name: "Run", FilePath: `services\order\main.go`}},
		Edges:       []*basetypes.Edge{{SourceFile: `services\order\main.go`}},
		ConstValues: []*basetypes.ConstValue{{FilePath: `services\order\main.go`}},
	}
	repairs, _, err := identity.ApplyIdentityScope(context.Background(), identity.ApplyOptions{RepoPrefix: idx.repoPrefix, WorkspaceID: idx.workspaceID, ProjectID: idx.projectIDForRelPath("services/order/main.go"), ScopeID: testScopeID(t, idx, "services/order/main.go"), RepositoryRoot: root, ProjectRoot: idx.projectRootForID(idx.projectIDForRelPath("services/order/main.go")), BuildIdentityProvider: idx.config.BuildIdentityProvider, FriendProjects: idx.config.FriendProjects}, result)
	require.NoError(t, err)
	require.Equal(t, 3, repairs.Paths)
	require.Greater(t, repairs.Total(), 0)
	require.Equal(t, "services/order/main.go", result.Nodes[0].FilePath)
	require.Equal(t, "services/order/main.go", result.Edges[0].SourceFile)
	require.Equal(t, "services/order/main.go", result.ConstValues[0].FilePath)
}

func testScopeID(t *testing.T, idx *Indexer, relPath string) string {
	t.Helper()
	projectID := idx.projectIDForRelPath(relPath)
	scopeID, err := idx.scopeIDForProject(projectID)
	require.NoError(t, err)
	return scopeID
}
