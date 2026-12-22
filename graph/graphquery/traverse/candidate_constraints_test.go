package traverse

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestCandidateProjectionUsesResolverConstraints covers concrete conflicts and conservative receiver boundaries.
func TestCandidateProjectionUsesResolverConstraints(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, scenario := range []string{"import", "receiver", "interface", "embedded", "missing parent", "unknown receiver"} {
			t.Run(backend+"/"+scenario, func(t *testing.T) {
				scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
				require.NoError(t, err)
				var store graph_store.ContextGraphWriter = graph_memory.New()
				if backend == "sqlite" {
					db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "constraints.sqlite"))
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, db.Close()) })
					require.NoError(t, db.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
					store = db
				}
				caller := &basetypes.Node{Name: "caller", Kind: basetypes.KindFunction}
				root := &basetypes.Node{Name: "Root", Kind: basetypes.KindType, FilePath: "calls.go", StartLine: 2}
				other := &basetypes.Node{Name: "Other", Kind: basetypes.KindType, FilePath: "calls.go", StartLine: 3}
				good := &basetypes.Node{Name: "Run", Kind: basetypes.KindMethod, TypeName: "Root"}
				bad := &basetypes.Node{Name: "Run", Kind: basetypes.KindMethod, TypeName: "Other"}
				wantBad := scenario != "receiver" && scenario != "import"
				if scenario == "interface" {
					root.Kind = basetypes.KindInterface
				}
				if scenario == "import" {
					good.Kind, bad.Kind = basetypes.KindFunction, basetypes.KindFunction
					good.TypeName, bad.TypeName = "", ""
					good.PkgName, bad.PkgName = "os", "unrelated"
				}
				nodes := []*basetypes.Node{caller, root, other, good, bad}
				for _, node := range nodes {
					node.ScopeID, node.WorkspaceID, node.RepoPrefix, node.ProjectID = scopeID, "workspace", "repo", "."
					node.Language = basetypes.LanguageGo
					if node.PkgName == "" {
						node.PkgName = "sample"
					}
					node.InitNodeID()
				}
				unknown := (basetypes.ToNode{NodeKind: good.Kind, Name: "Run", Language: basetypes.LanguageGo, ScopeID: scopeID}).ToNodeID()
				supports := []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}
				edge := &basetypes.Edge{From: caller.ID, To: unknown, SourceFile: "calls.go", Line: 10, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
					Meta: map[string]any{basetypes.MetaReceiverType: "Root", basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceTyped,
						basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: good.ID, Supports: supports}, {CandidateID: bad.ID, Supports: supports}}}}
				if scenario == "import" {
					edge.Meta[basetypes.MetaImportPath] = "os"
				}
				if scenario == "unknown receiver" {
					edge.Meta[basetypes.MetaReceiverType] = "Unknown"
				}
				edges := []*basetypes.Edge{edge}
				if scenario == "embedded" || scenario == "missing parent" {
					parent := bad.ID
					if scenario == "embedded" {
						parent = other.ID
					} else {
						parent = (basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Unavailable", Language: basetypes.LanguageGo, ScopeID: scopeID}).ToNodeID()
					}
					edges = append(edges, &basetypes.Edge{From: root.ID, To: parent, Kind: basetypes.EdgeComposes, Origin: basetypes.OriginASTResolved,
						Meta: map[string]any{basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded, basetypes.MetaPromotesMethods: true, basetypes.MetaEmbeddedPointer: false}})
				}
				require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
				engine, err := NewEngine(t.Context(), store)
				require.NoError(t, err)
				for _, direction := range []Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
					request := QueryRequest{Starts: []string{caller.ID}, Targets: []string{good.ID, bad.ID}, Direction: direction,
						Policy: Policy{Profile: basetypes.FlowCall, IncludePotentialCandidates: true, Budget: Budget{MaxPaths: 8, MaxDepth: 4}}}
					if direction == querypolicy.DirectionReverse {
						request.Starts, request.Targets = request.Targets, request.Starts
					}
					result, err := engine.QueryContext(t.Context(), request)
					require.NoError(t, err)
					var paths [][]string
					for _, path := range result.Paths {
						paths = append(paths, path.Nodes)
					}
					expected := [][]string{{caller.ID, good.ID}}
					if wantBad {
						expected = append(expected, []string{caller.ID, bad.ID})
					}
					require.ElementsMatch(t, expected, paths)
				}
				stored, err := store.GetOutEdgesContext(t.Context(), caller.ID)
				require.NoError(t, err)
				require.Len(t, stored, 1)
				require.Equal(t, unknown, stored[0].To)
			})
		}
	}
}
