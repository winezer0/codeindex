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
		source  string
		matched bool
		ruleID  string
	}{
		{
			name:   "external go fmt",
			target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Printf", PkgName: "fmt", Language: basetypes.LanguageGo, IsResolved: true},
			source: basetypes.SourceStd, matched: true, ruleID: "go-fmt-console-output",
		},
		{
			name:    "python builtin",
			target:  basetypes.ToNode{NodeKind: basetypes.KindBuiltin, Name: "print", PkgName: "builtins", Language: basetypes.LanguagePython, IsResolved: true},
			matched: true, ruleID: "python-builtins-console-output",
		},
		{
			name:   "javascript console",
			target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "log", Method: "log", PkgName: "console", Language: basetypes.LanguageJavaScript, IsResolved: true},
			source: basetypes.SourceDep, matched: true, ruleID: "javascript-console-output",
		},
		{
			name:   "typescript console",
			target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "info", Method: "info", PkgName: "console", Language: basetypes.LanguageTypeScript, IsResolved: true},
			source: basetypes.SourceDep, matched: true, ruleID: "typescript-console-output",
		},
		{
			name:    "java system",
			target:  basetypes.ToNode{NodeKind: basetypes.KindBuiltin, Name: "println", Method: "println", PkgName: "std", Language: basetypes.LanguageJava, IsResolved: true},
			matched: true, ruleID: "java-system-console-output",
		},
		{
			name:    "kotlin io",
			target:  basetypes.ToNode{NodeKind: basetypes.KindBuiltin, Name: "println", PkgName: "std", Language: basetypes.LanguageKotlin, IsResolved: true},
			matched: true, ruleID: "kotlin-system-console-output",
		},
		{
			name:    "local same name",
			target:  basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Printf", PkgName: "fmt", Language: basetypes.LanguageGo, FilePath: "main.go", IsResolved: true},
			matched: false,
		},
		{
			name:   "unlisted symbol",
			target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Sprintf", PkgName: "fmt", Language: basetypes.LanguageGo, IsResolved: true},
			source: basetypes.SourceStd, matched: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, Source: test.source, To: test.target.ToNodeID()}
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
		{name: "non call", edge: &basetypes.Edge{Kind: basetypes.EdgeReferences, Source: basetypes.SourceStd, To: basetypes.ToNode{Name: "Printf", PkgName: "fmt", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()}},
		{name: "unrelated external", edge: &basetypes.Edge{Kind: basetypes.EdgeCalls, Source: basetypes.SourceUnknown, To: basetypes.ToNode{Name: "Write", PkgName: "net/http", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, matched := filter.MatchCall(test.edge); matched {
				t.Fatal("unexpected match")
			}
		})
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
	if _, matched := filter.MatchBuiltin(local, basetypes.LanguagePython, "app", "print"); matched {
		t.Fatal("local file-backed builtin candidate was filtered")
	}
	if _, matched := filter.MatchBuiltin(&basetypes.Edge{Kind: basetypes.EdgeCalls, To: "UNRS::print"}, basetypes.LanguagePython, "app", "print"); matched {
		t.Fatal("mismatched non-empty package hint was inferred as builtins")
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
		source string
		rule   string
	}{
		{
			name:   "typescript receiver metadata",
			target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "info", Method: "info", TypeName: "*", Language: basetypes.LanguageTypeScript},
			meta:   map[string]any{"receiver": "console"},
			rule:   "typescript-console-output",
		},
		{
			name:   "java parser std target",
			target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "println", Method: "println", TypeName: "System", PkgName: "std", Language: basetypes.LanguageJava, IsResolved: true},
			rule:   "java-system-console-output",
		},
		{
			name:   "kotlin parser std target",
			target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "println", PkgName: "std", Language: basetypes.LanguageKotlin, IsResolved: true},
			rule:   "kotlin-system-console-output",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, Source: test.source, To: test.target.ToNodeID(), Meta: test.meta}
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
		pkg      string
		symbol   string
		wrongPkg string
		wrongSym string
		meta     map[string]any
		ruleID   string
	}{
		{name: "go", language: basetypes.LanguageGo, pkg: "fmt", symbol: "Printf", wrongPkg: "os", wrongSym: "Sprintf", ruleID: "go-fmt-console-output"},
		{name: "python", language: basetypes.LanguagePython, pkg: "builtins", symbol: "print", wrongPkg: "app", wrongSym: "repr", ruleID: "python-builtins-console-output"},
		{name: "javascript", language: basetypes.LanguageJavaScript, pkg: "console", symbol: "log", wrongPkg: "logger", wrongSym: "trace", ruleID: "javascript-console-output"},
		{name: "typescript", language: basetypes.LanguageTypeScript, pkg: "console", symbol: "info", wrongPkg: "logger", wrongSym: "trace", meta: map[string]any{"receiver": "console"}, ruleID: "typescript-console-output"},
		{name: "java", language: basetypes.LanguageJava, pkg: "std", symbol: "println", wrongPkg: "app", wrongSym: "trace", ruleID: "java-system-console-output"},
		{name: "kotlin", language: basetypes.LanguageKotlin, pkg: "std", symbol: "println", wrongPkg: "app", wrongSym: "trace", ruleID: "kotlin-system-console-output"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			positive := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: test.symbol, Method: test.symbol, PkgName: test.pkg, Language: test.language, IsResolved: true}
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
