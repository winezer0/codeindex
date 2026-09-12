package callfilter

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestLoadEmbeddedAndMatchTarget(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		target  basetypes.ToNode
		module  basetypes.ModuleClass
		matched bool
		ruleID  string
	}{
		{
			name:   "external go fmt",
			target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Printf", PkgName: "fmt", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageGo, IsResolved: true},
			module: basetypes.ModuleStandardLibrary, matched: true, ruleID: "go-fmt-console-output",
		},
		{
			name:   "scoped unresolved go fmt import candidate",
			target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Printf", PkgName: "fmt", FilePath: "main.go", ScopeID: "scope", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageGo},
			module: basetypes.ModuleStandardLibrary, matched: true, ruleID: "go-fmt-console-output",
		},
		{
			name:    "python builtin",
			target:  basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "print", SystemLayer: basetypes.SystemLayerBuiltin, Language: basetypes.LanguagePython, IsResolved: true},
			matched: true, ruleID: "python-builtins-console-output",
		},
		{
			name:    "parser-owned python builtin without package",
			target:  basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "print", Language: basetypes.LanguagePython, IsResolved: true},
			matched: false,
		},
		{
			name:   "javascript console",
			target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "log", Method: "log", PkgName: "console", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageJavaScript, IsResolved: true},
			module: basetypes.ModuleDependency, matched: true, ruleID: "javascript-console-output",
		},
		{
			name:   "typescript console",
			target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "info", Method: "info", PkgName: "console", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageTypeScript, IsResolved: true},
			module: basetypes.ModuleDependency, matched: true, ruleID: "typescript-console-output",
		},
		{
			name:    "java system",
			target:  basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "println", Method: "println", PkgName: "java.lang.System", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageJava, IsResolved: true},
			matched: true, ruleID: "java-system-console-output",
		},
		{
			name:    "kotlin io",
			target:  basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "println", PkgName: "kotlin.io", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageKotlin, IsResolved: true},
			matched: true, ruleID: "kotlin-system-console-output",
		},
		{
			name:    "parser-owned c stdlib layer",
			target:  basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "printf", PkgName: "stdio.h", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageC, IsResolved: true},
			matched: true, ruleID: "c-stdio-console-output",
		},
		{
			name:    "language builtin has no stdlib rule",
			target:  basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "len", SystemLayer: basetypes.SystemLayerBuiltin, Language: basetypes.LanguageGo, IsResolved: true},
			matched: false,
		},
		{
			name:    "local same name",
			target:  basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Printf", PkgName: "fmt", Language: basetypes.LanguageGo, FilePath: "main.go", IsResolved: true},
			matched: false,
		},
		{
			name:   "unlisted symbol",
			target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Sprintf", PkgName: "fmt", Language: basetypes.LanguageGo, IsResolved: true},
			module: basetypes.ModuleStandardLibrary, matched: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			meta := map[string]any(nil)
			if test.target.FilePath != "" {
				meta = map[string]any{
					basetypes.MetaImportPath: test.target.PkgName,
				}
			}
			edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, TargetModuleClass: test.module, To: test.target.ToNodeID(), Meta: meta}
			match, matched := filter.MatchCall(edge)
			if matched != test.matched {
				t.Fatalf("matched = %v, want %v", matched, test.matched)
			}
			if test.matched && match.RuleID != test.ruleID {
				t.Fatalf("rule = %q, want %q", match.RuleID, test.ruleID)
			}
		})
	}
}
func TestEmbeddedFingerprintIsStableAndNonEmpty(t *testing.T) {
	first := EmbeddedFingerprint()
	if first == "" || first == "unavailable" || first != EmbeddedFingerprint() {
		t.Fatalf("embedded fingerprint = %q", first)
	}
}
func TestMatchCallRejectsNonCallAndNonExternalTargets(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		edge *basetypes.Edge
	}{
		{name: "nil edge"},
		{name: "non call", edge: &basetypes.Edge{Kind: basetypes.EdgeReferences, TargetModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, To: basetypes.ToNode{Name: "Printf", PkgName: "fmt", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()}},
		{name: "unrelated external", edge: &basetypes.Edge{Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved, To: basetypes.ToNode{Name: "Write", PkgName: "net/http", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, matched := filter.MatchCall(test.edge); matched {
				t.Fatal("unexpected match")
			}
		})
	}
}
func TestCommandExecutionTargetsAreNotLowValueRules(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		target basetypes.ToNode
	}{
		{name: "c system", target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "system", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageC, IsResolved: true}},
		{name: "cpp system", target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "system", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageCpp, IsResolved: true}},
		{name: "csharp process start", target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Start", Method: "Start", TypeName: "Process", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageCSharp, IsResolved: true}},
		{name: "php system", target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "system", PkgName: "builtins", Language: basetypes.LanguagePHP, IsResolved: true}},
		{name: "rust command spawn", target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "spawn", Method: "spawn", TypeName: "Command", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageRust, IsResolved: true}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, matched := filter.MatchCall(&basetypes.Edge{Kind: basetypes.EdgeCalls, To: test.target.ToNodeID()}); matched {
				t.Fatal("command execution target was incorrectly classified as low-value")
			}
		})
	}
}
func TestMatchCallRejectsLocalSameNameTargetAcrossParserStdLanguages(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	local := []basetypes.ToNode{
		{NodeKind: basetypes.KindFunction, Name: "printf", FilePath: "main.c", Language: basetypes.LanguageC, IsResolved: true},
		{NodeKind: basetypes.KindFunction, Name: "printf", FilePath: "main.cpp", Language: basetypes.LanguageCpp, IsResolved: true},
		{NodeKind: basetypes.KindMethod, Name: "WriteLine", Method: "WriteLine", FilePath: "Program.cs", Language: basetypes.LanguageCSharp, IsResolved: true},
	}
	for _, target := range local {
		if _, matched := filter.MatchCall(&basetypes.Edge{Kind: basetypes.EdgeCalls, To: target.ToNodeID()}); matched {
			t.Fatalf("local target %q was incorrectly classified as low-value", target.Name)
		}
	}
}
func TestMatchBuiltinRequiresLocalPackageEvidence(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	local := &basetypes.Edge{
		Kind: basetypes.EdgeCalls,
		To: basetypes.ToNode{
			NodeKind: basetypes.KindFunction, Name: "print", Language: basetypes.LanguagePython,
			PkgName: "app", FilePath: "main.py", IsResolved: false,
		}.ToNodeID(),
	}
	if _, matched := filter.MatchCall(local, CallHint{Language: basetypes.LanguagePython, Package: "app", Symbol: "print"}); matched {
		t.Fatal("local file-backed builtin candidate was filtered")
	}
	if _, matched := filter.MatchCall(&basetypes.Edge{Kind: basetypes.EdgeCalls, To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "print", IsResolved: false}.ToNodeID()}, CallHint{Language: basetypes.LanguagePython, Package: "app", Symbol: "print"}); matched {
		t.Fatal("mismatched non-empty package hint was inferred as builtins")
	}
}

func TestMatchCallUsesExplicitSystemLayer(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	stdlibTarget := &basetypes.Edge{
		Kind: basetypes.EdgeCalls,
		To: basetypes.ToNode{
			NodeKind: basetypes.KindFunction, Name: "printf", PkgName: "stdio.h",
			SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageC,
			IsResolved: true,
		}.ToNodeID(),
	}
	match, matched := filter.MatchCall(stdlibTarget)
	if !matched || match.RuleID != "c-stdio-console-output" {
		t.Fatalf("parser stdlib target match = %#v, %v", match, matched)
	}

	intrinsic := &basetypes.Edge{
		Kind: basetypes.EdgeCalls,
		To: basetypes.ToNode{
			NodeKind: basetypes.KindFunction, Name: "len",
			SystemLayer: basetypes.SystemLayerBuiltin, Language: basetypes.LanguageGo,
			IsResolved: true,
		}.ToNodeID(),
	}
	if _, matched := filter.MatchCall(intrinsic); matched {
		t.Fatal("language builtin was treated as low-value console output")
	}
}

func TestMatchCallRejectsIncompleteStdlibIdentity(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{
		Kind: basetypes.EdgeCalls,
		To: basetypes.ToNode{
			NodeKind: basetypes.KindFunction, Name: "println",
			SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageRust, IsResolved: true,
		}.ToNodeID(),
	}
	if _, matched := filter.MatchCall(edge); matched {
		t.Fatal("incomplete standard-library identity matched a destructive filter rule")
	}
}

func TestEmbeddedRulesMatchParserSpecificTargets(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		target basetypes.ToNode
		meta   map[string]any
		rule   string
	}{
		{
			name:   "typescript receiver metadata",
			target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "info", Method: "info", TypeName: "*", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageTypeScript},
			meta:   map[string]any{"receiver": "console"},
			rule:   "typescript-console-output",
		},
		{
			name:   "java parser std target",
			target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "println", Method: "println", TypeName: "System", PkgName: "java.lang.System", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageJava, IsResolved: true},
			rule:   "java-system-console-output",
		},
		{
			name:   "kotlin parser std target",
			target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "println", PkgName: "kotlin.io", SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageKotlin, IsResolved: true},
			rule:   "kotlin-system-console-output",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, To: test.target.ToNodeID(), Meta: test.meta}
			match, matched := filter.MatchCall(edge)
			if !matched || match.RuleID != test.rule {
				t.Fatalf("match = %#v, matched = %v, want rule %q", match, matched, test.rule)
			}
		})
	}
}
func TestEmbeddedRulesRejectWrongPackageAndSymbol(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		target basetypes.ToNode
		meta   map[string]any
	}{
		{
			name:   "go wrong symbol",
			target: basetypes.ToNode{Name: "Sprintf", PkgName: "fmt", Language: basetypes.LanguageGo, IsResolved: true},
		},
		{
			name:   "python wrong package",
			target: basetypes.ToNode{Name: "print", PkgName: "app", Language: basetypes.LanguagePython, IsResolved: true},
		},
		{
			name:   "typescript wrong receiver",
			target: basetypes.ToNode{Name: "info", Method: "info", TypeName: "*", Language: basetypes.LanguageTypeScript},
			meta:   map[string]any{"receiver": "logger"},
		},
		{
			name: "c symbol from wrong stdlib package",
			target: basetypes.ToNode{
				NodeKind: basetypes.KindFunction, Name: "printf", PkgName: "stdlib.h",
				SystemLayer: basetypes.SystemLayerStdlib, Language: basetypes.LanguageC, IsResolved: true,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, To: test.target.ToNodeID(), Meta: test.meta}
			if _, matched := filter.MatchCall(edge); matched {
				t.Fatal("unexpected low-value rule match")
			}
		})
	}
}
func TestEachEmbeddedRuleHasPositiveAndNegativeCases(t *testing.T) {
	filter, err := LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		language string
		layer    basetypes.SystemLayer
		pkg      string
		symbol   string
		wrongPkg string
		wrongSym string
		meta     map[string]any
		ruleID   string
	}{
		{name: "go", language: basetypes.LanguageGo, layer: basetypes.SystemLayerStdlib, pkg: "fmt", symbol: "Printf", wrongPkg: "os", wrongSym: "Sprintf", ruleID: "go-fmt-console-output"},
		{name: "python", language: basetypes.LanguagePython, layer: basetypes.SystemLayerBuiltin, symbol: "print", wrongPkg: "app", wrongSym: "repr", ruleID: "python-builtins-console-output"},
		{name: "javascript", language: basetypes.LanguageJavaScript, layer: basetypes.SystemLayerStdlib, pkg: "console", symbol: "log", wrongPkg: "logger", wrongSym: "trace", ruleID: "javascript-console-output"},
		{name: "typescript", language: basetypes.LanguageTypeScript, layer: basetypes.SystemLayerStdlib, pkg: "console", symbol: "info", wrongPkg: "logger", wrongSym: "trace", meta: map[string]any{"receiver": "console"}, ruleID: "typescript-console-output"},
		{name: "java", language: basetypes.LanguageJava, layer: basetypes.SystemLayerStdlib, pkg: "java.lang.System", symbol: "println", wrongPkg: "app", wrongSym: "trace", ruleID: "java-system-console-output"},
		{name: "kotlin", language: basetypes.LanguageKotlin, layer: basetypes.SystemLayerStdlib, pkg: "kotlin.io", symbol: "println", wrongPkg: "app", wrongSym: "trace", ruleID: "kotlin-system-console-output"},
		{name: "c", language: basetypes.LanguageC, layer: basetypes.SystemLayerStdlib, pkg: "stdio.h", symbol: "printf", wrongPkg: "app", wrongSym: "scanf", ruleID: "c-stdio-console-output"},
		{name: "cpp", language: basetypes.LanguageCpp, layer: basetypes.SystemLayerStdlib, pkg: "cstdio", symbol: "printf", wrongPkg: "app", wrongSym: "scanf", ruleID: "cpp-stdio-console-output"},
		{name: "csharp", language: basetypes.LanguageCSharp, layer: basetypes.SystemLayerStdlib, pkg: "System.Console", symbol: "WriteLine", wrongPkg: "app", wrongSym: "ReadLine", ruleID: "csharp-console-output"},
		{name: "php", language: basetypes.LanguagePHP, layer: basetypes.SystemLayerBuiltin, symbol: "var_dump", wrongPkg: "app", wrongSym: "printf", ruleID: "php-builtins-console-output"},
		{name: "rust", language: basetypes.LanguageRust, layer: basetypes.SystemLayerStdlib, pkg: "std", symbol: "println", wrongPkg: "app", wrongSym: "dbg", ruleID: "rust-console-output"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			nodeKind := basetypes.KindFunction
			if test.language == basetypes.LanguagePHP {
				nodeKind = basetypes.KindFunction
			}
			positive := basetypes.ToNode{NodeKind: nodeKind, Name: test.symbol, Method: test.symbol, PkgName: test.pkg, SystemLayer: test.layer, Language: test.language, IsResolved: true}
			if test.language == basetypes.LanguageTypeScript {
				positive.PkgName = ""
				positive.TypeName = "*"
			}
			match, matched := filter.MatchCall(&basetypes.Edge{Kind: basetypes.EdgeCalls, To: positive.ToNodeID(), Meta: test.meta})
			if !matched || match.RuleID != test.ruleID {
				t.Fatalf("positive match = %#v, matched = %v, want %q", match, matched, test.ruleID)
			}
			wrongSymbol := positive
			wrongSymbol.Name, wrongSymbol.Method = test.wrongSym, test.wrongSym
			if _, matched := filter.MatchCall(&basetypes.Edge{Kind: basetypes.EdgeCalls, To: wrongSymbol.ToNodeID(), Meta: test.meta}); matched {
				t.Fatal("wrong symbol matched")
			}
			wrongPackage := positive
			wrongPackage.PkgName = test.wrongPkg
			wrongMeta := test.meta
			if test.language == basetypes.LanguageTypeScript {
				wrongMeta = map[string]any{"receiver": test.wrongPkg}
			}
			if _, matched := filter.MatchCall(&basetypes.Edge{Kind: basetypes.EdgeCalls, To: wrongPackage.ToNodeID(), Meta: wrongMeta}); matched {
				t.Fatal("wrong package matched")
			}
		})
	}
}
