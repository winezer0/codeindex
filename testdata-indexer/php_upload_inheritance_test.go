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
	assertPHPCallLookup(t, edges, "controller/UploadController.php", "upload")
	assertPHPCallLookup(t, edges, "upload/LocalFileUploader.php", "upload")
	assertPHPCallLookup(t, edges, "upload/OssFileUploader.php", "upload")
}

func findPHPDeclaration(nodes []*basetypes.Node, name string) *basetypes.Node {
	for _, node := range nodes {
		if node == nil || (node.Kind != basetypes.KindType && node.Kind != basetypes.KindInterface) || node.Name != name {
			continue
		}
		return node
	}
	return nil
}

func assertPHPExtends(t *testing.T, edges []*basetypes.Edge, fromName, targetName string) {
	t.Helper()
	assertPHPRelation(t, edges, basetypes.EdgeExtends, fromName, targetName)
}

func assertPHPImplements(t *testing.T, edges []*basetypes.Edge, fromName, targetName string) {
	t.Helper()
	assertPHPRelation(t, edges, basetypes.EdgeImplements, fromName, targetName)
}

func assertPHPRelation(t *testing.T, edges []*basetypes.Edge, kind basetypes.EdgeKind, fromName, targetName string) {
	t.Helper()
	for _, edge := range edges {
		if edge == nil || edge.Kind != kind {
			continue
		}
		from := basetypes.ParseUnifiedNodeID(edge.From)
		to := basetypes.ParseUnifiedNodeID(edge.To)
		if targetSymbolName(from) == fromName && targetSymbolName(to) == targetName {
			return
		}
	}
	t.Fatalf("missing PHP %s relation %s -> %s", kind, fromName, targetName)
}

func assertPHPCallLookup(t *testing.T, edges []*basetypes.Edge, sourceFile, fromName string) {
	t.Helper()
	matched := false
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, sourceFile) {
			continue
		}
		from := basetypes.ParseUnifiedNodeID(edge.From)
		to := basetypes.ParseUnifiedNodeID(edge.To)
		if targetSymbolName(from) != fromName {
			continue
		}
		matched = true
		t.Logf("PHP lookup %s:%s -> %s.%s origin=%s state=%d", sourceFile, fromName, to.TypeName, targetSymbolName(to), edge.Origin, edge.ResolutionState)
	}
	if !matched {
		t.Fatalf("missing PHP call %s:%s", sourceFile, fromName)
	}
}
