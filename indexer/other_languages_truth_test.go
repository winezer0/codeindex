package indexer_test

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestOtherLanguagesCrossFileTruth 验证其余已支持语言的代表性跨文件精确目标。
func TestOtherLanguagesCrossFileTruth(t *testing.T) {
	cases := []truthCase{
		{
			name: "c include selects exact function",
			files: map[string]string{
				"main.c": `#include "alpha/run.h"
int main() { return run(); }
`,
				"alpha/run.h": `int run() { return 1; }`,
				"beta/run.h":  `int run() { return 2; }`,
			},
			expected: truthRelation{
				name: "C main calls alpha run", from: truthNode{fileSuffix: "main.c", name: "main", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha/run.h", name: "run", kind: basetypes.KindFunction}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta/run.h", name: "run", kind: basetypes.KindFunction}},
			},
		},
		{
			name: "cpp receiver selects exact method",
			files: map[string]string{
				"invoke.cpp": `#include "alpha.hpp"
void invoke(Alpha& worker) { worker.run(); }
`,
				"alpha.hpp": `class Alpha { public: void run() {} };`,
				"beta.hpp":  `class Beta { public: void run() {} };`,
			},
			expected: truthRelation{
				name: "C++ invoke calls Alpha.run", from: truthNode{fileSuffix: "invoke.cpp", name: "invoke", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha.hpp", name: "run", kind: basetypes.KindMethod, typeName: "Alpha"}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta.hpp", name: "run", kind: basetypes.KindMethod, typeName: "Beta"}},
			},
		},
		{
			name: "csharp receiver selects exact method",
			files: map[string]string{
				"Invoker.cs": `class Invoker {
    void Invoke(Alpha worker) { worker.Run(); }
}`,
				"Alpha.cs": `class Alpha { public void Run() {} }`,
				"Beta.cs":  `class Beta { public void Run() {} }`,
			},
			expected: truthRelation{
				name: "C# Invoke calls Alpha.Run", from: truthNode{fileSuffix: "Invoker.cs", name: "Invoke", kind: basetypes.KindMethod, typeName: "Invoker"},
				to: truthNode{fileSuffix: "Alpha.cs", name: "Run", kind: basetypes.KindMethod, typeName: "Alpha"}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "Beta.cs", name: "Run", kind: basetypes.KindMethod, typeName: "Beta"}},
			},
		},
		{
			name: "javascript import alias selects exact function",
			files: map[string]string{
				"main.js": `import { execute as runService } from "./service.js";
export function main() { runService(); }`,
				"service.js": `export function execute() {}`,
				"other.js":   `export function execute() {}`,
			},
			expected: truthRelation{
				name: "JS alias calls service execute", from: truthNode{fileSuffix: "main.js", name: "main", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "service.js", name: "execute", kind: basetypes.KindFunction}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "other.js", name: "execute", kind: basetypes.KindFunction}},
			},
		},
		{
			name: "kotlin receiver selects exact method",
			files: map[string]string{
				"Invoker.kt": `class Invoker {
    fun invoke(worker: Alpha) { worker.run() }
}`,
				"Alpha.kt": `class Alpha { fun run() {} }`,
				"Beta.kt":  `class Beta { fun run() {} }`,
			},
			expected: truthRelation{
				name: "Kotlin invoke calls Alpha.run", from: truthNode{fileSuffix: "Invoker.kt", name: "invoke", kind: basetypes.KindMethod, typeName: "Invoker"},
				to: truthNode{fileSuffix: "Alpha.kt", name: "run", kind: basetypes.KindMethod, typeName: "Alpha"}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "Beta.kt", name: "run", kind: basetypes.KindMethod, typeName: "Beta"}},
			},
		},
		{
			name: "php require selects exact function",
			files: map[string]string{
				"main.php": `<?php
require_once __DIR__ . '/alpha.php';
function main() { run_service(); }
`,
				"alpha.php": `<?php function run_service() {}`,
				"beta.php":  `<?php function run_service() {}`,
			},
			expected: truthRelation{
				name: "PHP main calls alpha function", from: truthNode{fileSuffix: "main.php", name: "main", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha.php", name: "run_service", kind: basetypes.KindFunction}, kind: basetypes.EdgeCalls,
				line: 3, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta.php", name: "run_service", kind: basetypes.KindFunction}},
			},
		},
		{
			name: "python import selects exact function",
			files: map[string]string{
				"main.py": `from alpha import run
def main():
    run()
`,
				"alpha.py": `def run():
    pass
`,
				"beta.py": `def run():
    pass
`,
			},
			expected: truthRelation{
				name: "Python main calls alpha run", from: truthNode{fileSuffix: "main.py", name: "main", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha.py", name: "run", kind: basetypes.KindFunction}, kind: basetypes.EdgeCalls,
				line: 3, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta.py", name: "run", kind: basetypes.KindFunction}},
			},
		},
		{
			name: "rust module selects exact function",
			files: map[string]string{
				"main.rs": `mod alpha;
fn main() { alpha::run(); }
`,
				"alpha.rs": `pub fn run() {}`,
				"beta.rs":  `pub fn run() {}`,
			},
			expected: truthRelation{
				name: "Rust main calls alpha run", from: truthNode{fileSuffix: "main.rs", name: "main", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha.rs", name: "run", kind: basetypes.KindFunction}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta.rs", name: "run", kind: basetypes.KindFunction}},
			},
		},
	}

	runTruthCases(t, cases)
}
