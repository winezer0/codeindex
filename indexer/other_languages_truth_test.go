package indexer_test

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestOtherLanguagesCrossFileTruth verifies representative cross-file exact targets for other supported languages.
func TestOtherLanguagesCrossFileTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-language truth fixture in short mode")
	}
	cases := []truthCase{
		{
			name:     "c include selects exact function",
			language: basetypes.LanguageC,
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
			name:     "cpp receiver selects exact method",
			language: basetypes.LanguageCpp,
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
			name:     "csharp receiver selects exact method",
			language: basetypes.LanguageCSharp,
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
			name:     "javascript import alias selects exact function",
			language: basetypes.LanguageJavaScript,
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
			name:     "kotlin receiver selects exact method",
			language: basetypes.LanguageKotlin,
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
			name:     "php require selects exact function",
			language: basetypes.LanguagePHP,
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
				line: 3, boundary: true,
				forbidden: []truthNode{{fileSuffix: "beta.php", name: "run_service", kind: basetypes.KindFunction}},
			},
		},
		{
			name:     "python import selects exact function",
			language: basetypes.LanguagePython,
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
			name:     "rust module selects exact function",
			language: basetypes.LanguageRust,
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
		{
			name:     "c nested include selects exact function",
			language: basetypes.LanguageC,
			files: map[string]string{
				"src/main.c": `#include "../lib/service.h"
int main() { return execute(); }
`,
				"lib/service.h":   `int execute() { return 1; }`,
				"other/service.h": `int execute() { return 2; }`,
			},
			expected: truthRelation{
				name: "C nested include calls lib execute", from: truthNode{fileSuffix: "src/main.c", name: "main", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "lib/service.h", name: "execute", kind: basetypes.KindFunction}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "other/service.h", name: "execute", kind: basetypes.KindFunction}},
			},
		},
		{
			name:     "cpp include selects exact function",
			language: basetypes.LanguageCpp,
			files: map[string]string{
				"main.cpp": `#include "alpha/run.hpp"
int main() { return run(); }
`,
				"alpha/run.hpp": `int run() { return 1; }`,
				"beta/run.hpp":  `int run() { return 2; }`,
			},
			expected: truthRelation{
				name: "C++ main calls alpha run", from: truthNode{fileSuffix: "main.cpp", name: "main", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha/run.hpp", name: "run", kind: basetypes.KindFunction}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta/run.hpp", name: "run", kind: basetypes.KindFunction}},
			},
		},
		{
			name:     "csharp namespace alias selects exact method",
			language: basetypes.LanguageCSharp,
			files: map[string]string{
				"Program.cs": `using Service = Alpha.Service;
class Program { void Invoke() { Service.Run(); } }`,
				"Alpha.cs": `namespace Alpha { class Service { public static void Run() {} } }`,
				"Beta.cs":  `namespace Beta { class Service { public static void Run() {} } }`,
			},
			expected: truthRelation{
				name: "C# alias calls Alpha Service.Run", from: truthNode{fileSuffix: "Program.cs", name: "Invoke", kind: basetypes.KindMethod, typeName: "Program"},
				to: truthNode{fileSuffix: "Alpha.cs", name: "Run", kind: basetypes.KindMethod, typeName: "Service"}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "Beta.cs", name: "Run", kind: basetypes.KindMethod, typeName: "Service"}},
			},
		},
		{
			name:     "javascript receiver selects exact method",
			language: basetypes.LanguageJavaScript,
			files: map[string]string{
				"invoke.js": `import { Alpha } from "./alpha.js";
export function invoke() {
  const worker = new Alpha();
  worker.run();
}`,
				"alpha.js": `export class Alpha { run() {} }`,
				"beta.js":  `export class Beta { run() {} }`,
			},
			expected: truthRelation{
				name: "JS typed receiver calls Alpha.run", from: truthNode{fileSuffix: "invoke.js", name: "invoke", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha.js", name: "run", kind: basetypes.KindMethod, typeName: "Alpha"}, kind: basetypes.EdgeCalls,
				line: 4, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta.js", name: "run", kind: basetypes.KindMethod, typeName: "Beta"}},
			},
		},
		{
			name:     "kotlin import alias selects exact function",
			language: basetypes.LanguageKotlin,
			files: map[string]string{
				"app/Main.kt": `package app
import alpha.execute as runService
fun main() { runService() }`,
				"alpha/Service.kt": `package alpha
fun execute() {}`,
				"beta/Service.kt": `package beta
fun execute() {}`,
			},
			expected: truthRelation{
				name: "Kotlin alias calls alpha execute", from: truthNode{fileSuffix: "app/Main.kt", name: "main", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha/Service.kt", name: "execute", kind: basetypes.KindFunction}, kind: basetypes.EdgeCalls,
				line: 3, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta/Service.kt", name: "execute", kind: basetypes.KindFunction}},
			},
		},
		{
			name:     "php receiver selects exact method",
			language: basetypes.LanguagePHP,
			files: map[string]string{
				"invoke.php": `<?php
function invoke(Alpha $worker) { $worker->run(); }`,
				"Alpha.php": `<?php class Alpha { public function run() {} }`,
				"Beta.php":  `<?php class Beta { public function run() {} }`,
			},
			expected: truthRelation{
				name: "PHP receiver calls Alpha.run", from: truthNode{fileSuffix: "invoke.php", name: "invoke", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "Alpha.php", name: "run", kind: basetypes.KindMethod, typeName: "Alpha"}, kind: basetypes.EdgeCalls,
				line: 2, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "Beta.php", name: "run", kind: basetypes.KindMethod, typeName: "Beta"}},
			},
		},
		{
			name:     "python import alias selects exact function",
			language: basetypes.LanguagePython,
			files: map[string]string{
				"main.py": `from alpha import run as execute
def main():
    execute()
`,
				"alpha.py": `def run():
    pass
`,
				"beta.py": `def run():
    pass
`,
			},
			expected: truthRelation{
				name: "Python alias calls alpha run", from: truthNode{fileSuffix: "main.py", name: "main", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha.py", name: "run", kind: basetypes.KindFunction}, kind: basetypes.EdgeCalls,
				line: 3, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta.py", name: "run", kind: basetypes.KindFunction}},
			},
		},
		{
			name:     "rust receiver selects exact method",
			language: basetypes.LanguageRust,
			files: map[string]string{
				"invoke.rs": `fn invoke() { let worker: Alpha = todo!(); worker.run(); }`,
				"alpha.rs":  `pub struct Alpha; impl Alpha { pub fn run(&self) {} }`,
				"beta.rs":   `pub struct Beta; impl Beta { pub fn run(&self) {} }`,
			},
			expected: truthRelation{
				name: "Rust receiver calls Alpha.run", from: truthNode{fileSuffix: "invoke.rs", name: "invoke", kind: basetypes.KindFunction},
				to: truthNode{fileSuffix: "alpha.rs", name: "run", kind: basetypes.KindMethod, typeName: "Alpha"}, kind: basetypes.EdgeCalls,
				line: 1, origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{{fileSuffix: "beta.rs", name: "run", kind: basetypes.KindMethod, typeName: "Beta"}},
			},
		},
	}
	runTruthCases(t, cases, map[string]int{
		basetypes.LanguageC:          2,
		basetypes.LanguageCpp:        2,
		basetypes.LanguageCSharp:     2,
		basetypes.LanguageJavaScript: 2,
		basetypes.LanguageKotlin:     2,
		basetypes.LanguagePHP:        2,
		basetypes.LanguagePython:     2,
		basetypes.LanguageRust:       2,
	})
}
