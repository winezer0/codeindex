package indexer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

type lowValueFilterFixture struct {
	name         string
	path         string
	goModule     string
	source       string
	language     string
	packageName  string
	symbol       string
	businessName string
	parserOwned  bool
}

// TestLowValueCallFilterRealLanguageFixtures verifies parser-to-resolver behavior for every embedded rule.
func TestLowValueCallFilterRealLanguageFixtures(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-language indexer fixture in short mode")
	}
	fixtures := []lowValueFilterFixture{
		{
			name: "go fmt", path: "main.go", goModule: "example.com/filter",
			source: `package main
import "fmt"
func goBusiness() {}
func main() { fmt.Printf("noise"); goBusiness() }
`, language: basetypes.LanguageGo, packageName: "fmt", symbol: "Printf", businessName: "goBusiness",
		},
		{
			name: "python builtins", path: "main.py",
			source: `def py_business():
    pass
def main():
    print("noise")
    py_business()
		`, language: basetypes.LanguagePython, packageName: "", symbol: "print", businessName: "py_business",
		},
		{
			name: "javascript console", path: "main.js",
			source: `function jsBusiness() {}
function main() { console.log("noise"); jsBusiness(); }
		`, language: basetypes.LanguageJavaScript, packageName: "", symbol: "log", businessName: "jsBusiness",
		},
		{
			name: "typescript console", path: "main.ts",
			source: `function tsBusiness(): void {}
function main(): void { console.info("noise"); tsBusiness(); }
		`, language: basetypes.LanguageTypeScript, packageName: "", symbol: "info", businessName: "tsBusiness",
		},
		{
			name: "java system", path: "Main.java",
			source: `class Main {
    static void javaBusiness() {}
    public static void main(String[] args) { System.out.println("noise"); javaBusiness(); }
}
		`, language: basetypes.LanguageJava, packageName: "java.lang.System", symbol: "println", businessName: "javaBusiness", parserOwned: true,
		},
		{
			name: "kotlin io", path: "Main.kt",
			source: `fun kotlinBusiness() {}
fun main() { println("noise"); kotlinBusiness() }
		`, language: basetypes.LanguageKotlin, packageName: "kotlin.io", symbol: "println", businessName: "kotlinBusiness", parserOwned: true,
		},
		{
			name: "c stdio", path: "main.c",
			source: `#include <stdio.h>
void cBusiness() {}
int main() { printf("noise"); cBusiness(); return 0; }
`, language: basetypes.LanguageC, packageName: "stdio.h", symbol: "printf", businessName: "cBusiness", parserOwned: true,
		},
		{
			name: "cpp stdio", path: "main.cpp",
			source: `#include <cstdio>
void cppBusiness() {}
int main() { printf("noise"); cppBusiness(); return 0; }
`, language: basetypes.LanguageCpp, packageName: "cstdio", symbol: "printf", businessName: "cppBusiness", parserOwned: true,
		},
		{
			name: "csharp console", path: "Program.cs",
			source: `using System;
class Program { static void csBusiness() {} static void Main() { Console.WriteLine("noise"); csBusiness(); } }
		`, language: basetypes.LanguageCSharp, packageName: "System.Console", symbol: "WriteLine", businessName: "csBusiness", parserOwned: true,
		},
		{
			name: "php output", path: "main.php",
			source: `<?php
function phpBusiness() {}
function main() { var_dump("noise"); phpBusiness(); }
`, language: basetypes.LanguagePHP, packageName: "", symbol: "var_dump", businessName: "phpBusiness",
		},
		{
			name: "rust println", path: "main.rs",
			source: `fn rs_business() {}
fn main() { println!("noise"); rs_business(); }
		`, language: basetypes.LanguageRust, packageName: "std", symbol: "println", businessName: "rs_business", parserOwned: true,
		},
	}
	for _, fixture := range fixtures {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			if fixture.goModule != "" {
				writeFileT(t, dir, "go.mod", "module "+fixture.goModule+"\ngo 1.21\n")
			}
			writeFileT(t, dir, fixture.path, fixture.source)
			idx := newTestIndexer(t)
			idx.Phase0PreScan(dir)
			require.NotNil(t, idx.prectx)
			before, err := idx.indexPrecontext(ctx, idx.prectx, false)
			require.NoError(t, err)
			require.NotNil(t, before)
			beforeEdges := graph_testutil.AllEdges(t, ctx, idx.graph)
			require.Positive(t, countCallsByName(beforeEdges, fixture.businessName), "business call was not persisted; edges=%v", edgeTargetSummaries(beforeEdges))
			if count := countLowValueCalls(beforeEdges, fixture); count == 0 && !fixture.parserOwned {
				t.Fatalf("fixture did not produce the expected parser target; edges=%v", edgeTargetSummaries(beforeEdges))
			}
			_, err = idx.Phase3ResolveGraphReport(ctx)
			require.NoError(t, err)
			afterEdges := graph_testutil.AllEdges(t, ctx, idx.graph)
			if count := countLowValueCalls(afterEdges, fixture); count != 0 {
				t.Fatalf("low-value call remained after resolver filtering; edges=%v", edgeTargetSummaries(afterEdges))
			}
			require.Positive(t, countCallsByName(afterEdges, fixture.businessName), "business call was unexpectedly removed; edges=%v", edgeTargetSummaries(afterEdges))
		})
	}
}

func TestRuntimeDetectionMaterializationPersistenceAndFiltering(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping runtime indexing integration fixture in short mode")
	}
	ctx := context.Background()
	dir := t.TempDir()
	writeFileT(t, dir, "tsconfig.json", `{"compilerOptions":{"lib":["DOM"]}}`)
	writeFileT(t, dir, "main.ts", `function main(): void { fetch("/api"); console.info("noise"); }`)
	idx := newTestIndexer(t)
	idx.Phase0PreScan(dir)
	report, err := idx.indexPrecontext(ctx, idx.prectx, false)
	require.NoError(t, err)
	require.NotNil(t, report)

	before := graph_testutil.AllEdges(t, ctx, idx.graph)
	require.True(t, hasResolvedRuntimeCall(before, "fetch", "web"), "runtime global was not materialized and persisted")
	_, err = idx.Phase3ResolveGraphReport(ctx)
	require.NoError(t, err)
	after := graph_testutil.AllEdges(t, ctx, idx.graph)
	require.True(t, hasResolvedRuntimeCall(after, "fetch", "web"), "runtime call was unexpectedly removed")
	require.Zero(t, countCallsByName(after, "info"), "console call survived low-value filtering")
}

func hasResolvedRuntimeCall(edges []*basetypes.Edge, name, packageName string) bool {
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.IsResolved && target.Name == name && target.PkgName == packageName && target.SystemLayer == basetypes.SystemLayerStdlib {
			return true
		}
	}
	return false
}
func edgeTargetSummaries(edges []*basetypes.Edge) []string {
	out := make([]string, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		out = append(out, edge.To)
	}
	return out
}
func countLowValueCalls(edges []*basetypes.Edge, fixture lowValueFilterFixture) int {
	count := 0
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		symbol := target.Name
		if target.Method != "" {
			symbol = target.Method
		}
		if target.Language == fixture.language && target.PkgName == fixture.packageName && symbol == fixture.symbol {
			count++
		}
	}
	return count
}
func countCallsByName(edges []*basetypes.Edge, name string) int {
	count := 0
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name == name || target.Method == name {
			count++
		}
	}
	return count
}
