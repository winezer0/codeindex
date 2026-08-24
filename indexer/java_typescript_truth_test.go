package indexer_test

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestJavaCrossFileTruth verifies the exact targets of Java same-name imports and receiver types.
func TestJavaCrossFileTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file truth fixture in short mode")
	}
	cases := []truthCase{
		{
			name:     "same name imported class",
			language: basetypes.LanguageJava,
			files: map[string]string{
				"app/Main.java": `package app;
import alpha.Service;
class Main { void invoke() { Service.execute(); } }
`,
				"alpha/Service.java": `package alpha;
public class Service { public static void execute() {} }
`,
				"beta/Service.java": `package beta;
public class Service { public static void execute() {} }
`,
			},
			expected: truthRelation{
				name:   "Main.invoke calls alpha Service.execute",
				from:   truthNode{fileSuffix: "app/Main.java", name: "invoke", kind: basetypes.KindMethod, typeName: "Main"},
				to:     truthNode{fileSuffix: "alpha/Service.java", name: "execute", kind: basetypes.KindMethod, typeName: "Service"},
				kind:   basetypes.EdgeCalls,
				line:   3,
				origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{
					{fileSuffix: "beta/Service.java", name: "execute", kind: basetypes.KindMethod, typeName: "Service"},
				},
			},
		},
		{
			name:     "receiver type",
			language: basetypes.LanguageJava,
			files: map[string]string{
				"app/Invoker.java": `package app;
class Invoker { void invoke(Alpha worker) { worker.run(); } }
`,
				"app/Alpha.java": `package app;
class Alpha { void run() {} }
`,
				"app/Beta.java": `package app;
class Beta { void run() {} }
`,
			},
			expected: truthRelation{
				name:   "Invoker.invoke calls Alpha.run",
				from:   truthNode{fileSuffix: "app/Invoker.java", name: "invoke", kind: basetypes.KindMethod, typeName: "Invoker"},
				to:     truthNode{fileSuffix: "app/Alpha.java", name: "run", kind: basetypes.KindMethod, typeName: "Alpha"},
				kind:   basetypes.EdgeCalls,
				line:   2,
				origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{
					{fileSuffix: "app/Beta.java", name: "run", kind: basetypes.KindMethod, typeName: "Beta"},
				},
			},
		},
	}

	runTruthCases(t, cases, map[string]int{basetypes.LanguageJava: 2})
}

// TestTypeScriptCrossFileTruth verifies three categories of high-risk cross-file targets in TypeScript.
func TestTypeScriptCrossFileTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file truth fixture in short mode")
	}
	cases := []truthCase{
		{
			name:     "same name symbols",
			language: basetypes.LanguageTypeScript,
			files: map[string]string{
				"main.ts": `import { run } from "./alpha";
export function main() { run(); }
`,
				"alpha.ts": `export function run() {}`,
				"beta.ts":  `export function run() {}`,
			},
			expected: truthRelation{
				name:   "main calls alpha run",
				from:   truthNode{fileSuffix: "main.ts", name: "main", kind: basetypes.KindFunction},
				to:     truthNode{fileSuffix: "alpha.ts", name: "run", kind: basetypes.KindFunction},
				kind:   basetypes.EdgeCalls,
				line:   2,
				origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{
					{fileSuffix: "beta.ts", name: "run", kind: basetypes.KindFunction},
				},
			},
		},
		{
			name:     "receiver type",
			language: basetypes.LanguageTypeScript,
			files: map[string]string{
				"invoke.ts": `import { Alpha } from "./alpha";
export function invoke(worker: Alpha) { worker.run(); }
`,
				"alpha.ts": `export class Alpha { run(): void {} }`,
				"beta.ts":  `export class Beta { run(): void {} }`,
			},
			expected: truthRelation{
				name:     "invoke calls Alpha.run",
				from:     truthNode{fileSuffix: "invoke.ts", name: "invoke", kind: basetypes.KindFunction},
				to:       truthNode{fileSuffix: "alpha.ts", name: "run", kind: basetypes.KindMethod, typeName: "Alpha"},
				kind:     basetypes.EdgeCalls,
				line:     2,
				boundary: true,
				forbidden: []truthNode{
					{fileSuffix: "beta.ts", name: "run", kind: basetypes.KindMethod, typeName: "Beta"},
				},
			},
		},
		{
			name:     "import alias",
			language: basetypes.LanguageTypeScript,
			files: map[string]string{
				"main.ts": `import { execute as runService } from "./service";
export function main() { runService(); }
`,
				"service.ts": `export function execute() {}`,
				"other.ts":   `export function execute() {}`,
			},
			expected: truthRelation{
				name:   "alias calls service execute",
				from:   truthNode{fileSuffix: "main.ts", name: "main", kind: basetypes.KindFunction},
				to:     truthNode{fileSuffix: "service.ts", name: "execute", kind: basetypes.KindFunction},
				kind:   basetypes.EdgeCalls,
				line:   2,
				origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{
					{fileSuffix: "other.ts", name: "execute", kind: basetypes.KindFunction},
				},
			},
		},
	}

	runTruthCases(t, cases, map[string]int{basetypes.LanguageTypeScript: 3})
}
