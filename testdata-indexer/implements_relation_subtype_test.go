package testdata_indexer_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

type implementsSubtypeCase struct {
	name       string
	dir        string
	fromName   string
	targetName string
	subtype    string
}

// TestIndexer_ImplementsEdgesCarryRelationSubtype 验证 implements 边带有关系子类型。
func TestIndexer_ImplementsEdgesCarryRelationSubtype(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)

	cases := []implementsSubtypeCase{
		{name: "java explicit implements", dir: "java", fromName: "InterfaceImpl", targetName: "VulnRunner", subtype: basetypes.RelationSubtypeInterfaceImpl},
		{name: "typescript explicit implements", dir: "ts", fromName: "InterfaceImpl", targetName: "VulnRunner", subtype: basetypes.RelationSubtypeInterfaceImpl},
		{name: "php explicit implements", dir: "php", fromName: "InterfaceImpl", targetName: "VulnRunner", subtype: basetypes.RelationSubtypeInterfaceImpl},
		{name: "go inferred implements", dir: "go", fromName: "InterfaceImpl", targetName: "VulnRunner", subtype: basetypes.RelationSubtypeInferredMethodSet},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			edges, _, _, _, _, _, _, _ := indexerRun(t, filepath.Join(repoRoot, "testdata", tc.dir))
			edge := findImplementsEdge(edges, tc.fromName, tc.targetName)
			require.NotNil(t, edge, "expected implements edge %s -> %s", tc.fromName, tc.targetName)
			require.Equal(t, tc.subtype, edge.Meta[basetypes.MetaRelationSubtype])
		})
	}
}

// TestIndexer_JavaEmptyAnnotationInterfacesDoNotInferImplements 验证空接口/注解不会触发全量 implements 推断。
func TestIndexer_JavaEmptyAnnotationInterfacesDoNotInferImplements(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)

	edges, _, _, _, _, _, _, _ := indexerRun(t, filepath.Join(repoRoot, "testdata", "java"))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeImplements {
			continue
		}
		target := basetypes.ParseUnifiedNodeID(edge.To)
		require.NotEqual(t, "SpringBootApplication", targetSymbolName(target), "annotation type must not be inferred as implemented")
		require.NotEqual(t, "RestController", targetSymbolName(target), "annotation type must not be inferred as implemented")
		require.NotEqual(t, "GetMapping", targetSymbolName(target), "annotation type must not be inferred as implemented")
	}
}

// TestIndexer_JavaExplicitImplementsDoesNotDuplicateInferred 验证显式 implements 不再被方法集推断重复表达。
func TestIndexer_JavaExplicitImplementsDoesNotDuplicateInferred(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)

	edges, _, _, _, _, _, _, _ := indexerRun(t, filepath.Join(repoRoot, "testdata", "java"))
	count := 0
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeImplements {
			continue
		}
		from := basetypes.ParseUnifiedNodeID(edge.From)
		to := basetypes.ParseUnifiedNodeID(edge.To)
		if targetSymbolName(from) == "InterfaceImpl" && relationTargetMatches(to, "VulnRunner") {
			count++
		}
	}
	require.Equal(t, 1, count, "explicit Java implements should not be duplicated by method-set inference")
}

// TestIndexer_GoImplicitImplementsStillInferred 验证 Go 隐式接口实现仍可由方法集推断。
func TestIndexer_GoImplicitImplementsStillInferred(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)

	edges, _, _, _, _, _, _, _ := indexerRun(t, filepath.Join(repoRoot, "testdata", "go"))
	edge := findImplementsEdge(edges, "InterfaceImpl", "VulnRunner")
	require.NotNil(t, edge, "Go implicit implementation should be inferred")
	require.Equal(t, basetypes.RelationSubtypeInferredMethodSet, edge.Meta[basetypes.MetaRelationSubtype])
}

func findImplementsEdge(edges []*basetypes.Edge, fromName, targetName string) *basetypes.Edge {
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeImplements {
			continue
		}
		from := basetypes.ParseUnifiedNodeID(edge.From)
		to := basetypes.ParseUnifiedNodeID(edge.To)
		if targetSymbolName(from) == fromName && relationTargetMatches(to, targetName) {
			return edge
		}
	}
	return nil
}

func relationTargetMatches(target basetypes.ToNode, targetName string) bool {
	if targetSymbolName(target) == targetName {
		return true
	}
	return strings.HasSuffix(target.PkgName, "."+targetName) || strings.HasSuffix(target.PkgName, "/"+targetName)
}
