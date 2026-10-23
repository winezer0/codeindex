package testdata_indexer_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexer_PHPSimpleUploadLookup verifies inheritance and upload call lookup in the shared PHP fixture.
func TestIndexer_PHPSimpleUploadLookup(t *testing.T) {
	edges, nodes, fileCount, nodeCount, edgeCount, failedFiles, _, _ := indexerRun(t, simpleFixturePath("php"))
	require.Zero(t, failedFiles, "PHP simple fixture must index without failed files")
	require.GreaterOrEqual(t, fileCount, 8, "PHP simple fixture should contain the upload classes")
	require.Greater(t, nodeCount, 0, "PHP simple fixture should produce nodes")
	require.Greater(t, edgeCount, 0, "PHP simple fixture should produce edges")
	for _, want := range []string{
		"BaseController",
		"UploadController",
		"FileUploader",
		"AbstractFileUploader",
		"LocalFileUploader",
		"OssFileUploader",
		"UploadService",
		"OssClient",
	} {
		require.NotNil(t, findPHPDeclaration(nodes, want), "expected PHP declaration %s to be indexed", want)
	}
	assertPHPExtends(t, edges, "UploadController", "BaseController")
	assertPHPExtends(t, edges, "LocalFileUploader", "AbstractFileUploader")
	assertPHPExtends(t, edges, "OssFileUploader", "AbstractFileUploader")
	assertPHPImplements(t, edges, "AbstractFileUploader", "FileUploader")
	assertPHPCallTarget(t, edges, phpCallExpectation{"controller/UploadController.php", "UploadController", "upload", "UploadService", "upload"})
	assertPHPCallTarget(t, edges, phpCallExpectation{"upload/UploadService.php", "UploadService", "upload", "FileUploader", "upload"})
	assertPHPCallTarget(t, edges, phpCallExpectation{"upload/OssFileUploader.php", "OssFileUploader", "upload", "OssClient", "putObject"})
	assertPHPCallTarget(t, edges, phpCallExpectation{"upload/LocalFileUploader.php", "LocalFileUploader", "upload", "AbstractFileUploader", "validate"})
	assertPHPCallTarget(t, edges, phpCallExpectation{"upload/OssFileUploader.php", "OssFileUploader", "upload", "AbstractFileUploader", "validate"})
	assertPHPCallAbsent(t, edges, phpCallExpectation{"controller/UploadController.php", "UploadController", "upload", "UploadController", "upload"})
	assertPHPCallAbsent(t, edges, phpCallExpectation{"upload/UploadService.php", "UploadService", "upload", "UploadService", "upload"})
	t.Run("phpvulnweb resolution coverage", func(t *testing.T) {
		edges, _, _, _, _, failedFiles, _, _ := indexerRunWithConfig(t, simpleFixturePath("phpvulnweb"), newWebUICompatibleIndexerConfig())
		require.Zero(t, failedFiles, "PHP vulnerability web fixture must index without failed files")
		assertPHPIncludeConstructBoundaries(t, edges)
		requireEdgeResolutionCoverage(t, "vulndemo/simple/phpvulnweb", edges, 165, 90)
	})
}

// assertPHPIncludeConstructBoundaries keeps reserved constructs resolvable while included symbols remain uncertain.
func assertPHPIncludeConstructBoundaries(t *testing.T, edges []*basetypes.Edge) {
	t.Helper()
	constructs, unknown := 0, 0
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name == "isset" || target.Name == "empty" {
			require.Equal(t, basetypes.KindFunction, target.NodeKind)
			require.Equal(t, basetypes.SystemLayerBuiltin, target.SystemLayer)
			require.Equal(t, basetypes.ResolutionResolved, basetypes.EffectiveEdgeResolutionState(edge))
			require.NotZero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
			require.Equal(t, basetypes.LexicalUnknown, edge.Meta[basetypes.MetaLexicalState])
			constructs++
		}
		if basetypes.IsUnresolvedTarget(edge.To) {
			require.Equal(t, basetypes.LexicalUnknown, edge.Meta[basetypes.MetaLexicalState])
			require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
			unknown++
		}
	}
	require.Equal(t, 9, constructs)
	require.Equal(t, 13, unknown)
}

// findPHPDeclaration finds a PHP class or interface declaration by name.
func findPHPDeclaration(nodes []*basetypes.Node, name string) *basetypes.Node {
	for _, node := range nodes {
		if node == nil || (node.Kind != basetypes.KindType && node.Kind != basetypes.KindInterface) || node.Name != name {
			continue
		}
		return node
	}
	return nil
}

// assertPHPExtends checks one PHP class extension relation.
func assertPHPExtends(t *testing.T, edges []*basetypes.Edge, fromName, targetName string) {
	t.Helper()
	assertPHPRelation(t, edges, basetypes.EdgeExtends, fromName, targetName)
}

// assertPHPImplements checks one PHP interface implementation relation.
func assertPHPImplements(t *testing.T, edges []*basetypes.Edge, fromName, targetName string) {
	t.Helper()
	assertPHPRelation(t, edges, basetypes.EdgeImplements, fromName, targetName)
}

// assertPHPRelation checks a named PHP structural relation.
func assertPHPRelation(t *testing.T, edges []*basetypes.Edge, kind basetypes.EdgeKind, fromName, targetName string) {
	t.Helper()
	for _, edge := range edges {
		if edge == nil || edge.Kind != kind {
			continue
		}
		from := basetypes.ToNodeFromID(edge.From)
		to := basetypes.ToNodeFromID(edge.To)
		if targetSymbolName(from) == fromName && targetSymbolName(to) == targetName {
			return
		}
	}
	t.Fatalf("missing PHP %s relation %s -> %s", kind, fromName, targetName)
}

type phpCallExpectation struct {
	sourceFile   string
	fromType     string
	fromMethod   string
	targetType   string
	targetMethod string
}

// assertPHPCallTarget checks an exact resolved PHP method call.
func assertPHPCallTarget(t *testing.T, edges []*basetypes.Edge, want phpCallExpectation) {
	t.Helper()
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, want.sourceFile) {
			continue
		}
		from := basetypes.ToNodeFromID(edge.From)
		to := basetypes.ToNodeFromID(edge.To)
		if from.TypeName != strings.ToLower(want.fromType) || targetSymbolName(from) != want.fromMethod ||
			to.TypeName != strings.ToLower(want.targetType) || targetSymbolName(to) != want.targetMethod {
			continue
		}
		require.Equal(t, basetypes.ResolutionResolved, edge.ResolutionState)
		require.Equal(t, basetypes.OriginASTResolved, edge.Origin)
		return
	}
	t.Fatalf("missing resolved PHP call %s.%s -> %s.%s in %s", want.fromType, want.fromMethod, want.targetType, want.targetMethod, want.sourceFile)
}

// assertPHPCallAbsent rejects a forbidden PHP method call target.
func assertPHPCallAbsent(t *testing.T, edges []*basetypes.Edge, want phpCallExpectation) {
	t.Helper()
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, want.sourceFile) {
			continue
		}
		from := basetypes.ToNodeFromID(edge.From)
		to := basetypes.ToNodeFromID(edge.To)
		if from.TypeName == strings.ToLower(want.fromType) && targetSymbolName(from) == want.fromMethod &&
			to.TypeName == strings.ToLower(want.targetType) && targetSymbolName(to) == want.targetMethod {
			t.Fatalf("unexpected PHP call %s.%s -> %s.%s in %s", want.fromType, want.fromMethod, want.targetType, want.targetMethod, want.sourceFile)
		}
	}
}
