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
			target:  basetypes.ToNode{NodeKind: basetypes.KindBuiltin, Name: "println", Method: "println", PkgName: "java.lang.System.out", Language: basetypes.LanguageJava, IsResolved: true},
			matched: true, ruleID: "java-system-console-output",
		},
		{
			name:    "kotlin io",
			target:  basetypes.ToNode{NodeKind: basetypes.KindBuiltin, Name: "println", PkgName: "kotlin.io", Language: basetypes.LanguageKotlin, IsResolved: true},
			matched: true, ruleID: "kotlin-system-console-output",
		},
		{
			name:    "ruby kernel",
			target:  basetypes.ToNode{NodeKind: basetypes.KindBuiltin, Name: "puts", PkgName: "Kernel", Language: basetypes.LanguageRuby, IsResolved: true},
			matched: true, ruleID: "ruby-kernel-console-output",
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
