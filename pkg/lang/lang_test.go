package lang

import (
	"testing"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		input string
		want  ID
	}{
		{"go", Go},
		{"Go", Go},
		{"golang", Go},
		{"GOLANG", Go},
		{"java", Java},
		{"JAVA", Java},
		{"javascript", JavaScript},
		{"JavaScript", JavaScript},
		{"js", JavaScript},
		{"JS", JavaScript},
		{"typescript", TypeScript},
		{"TypeScript", TypeScript},
		{"ts", TypeScript},
		{"TS", TypeScript},
		{"csharp", CSharp},
		{"c_sharp", CSharp},
		{"c#", CSharp},
		{"cs", CSharp},
		{"c++", Cpp},
		{"CPP", Cpp},
		{"cxx", Cpp},
		{"python", Python},
		{"py", Python},
		{"ruby", Ruby},
		{"rb", Ruby},
		{"rust", Rust},
		{"rs", Rust},
		{"  js  ", JavaScript},
	}
	for _, tt := range tests {
		got := Normalize(tt.input)
		if got != tt.want {
			t.Errorf("Normalize(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestNormalizeUnknown(t *testing.T) {
	got := Normalize("unknown_lang_99")
	if got != "unknown_lang_99" {
		t.Errorf("Normalize(unknown) = %q, want %q", got, "unknown_lang_99")
	}
}

func TestOf(t *testing.T) {
	checks := []struct {
		lang     string
		overload OverloadStyle
		object   ObjectModel
		dispatch DispatchKind
		param    ParamStyle
	}{
		{"c", OverloadNone, ObjNone, DispatchStatic, ParamFixed},
		{"rust", OverloadNone, ObjTrait, DispatchStatic, ParamFixed},
		{"go", OverloadNone, ObjStruct, DispatchInterface, ParamVariadicSuffix},
		{"java", OverloadFull, ObjClass, DispatchVirtual, ParamVariadicSuffix},
		{"cpp", OverloadFull, ObjClass, DispatchVirtual, ParamMixed},
		{"python", OverloadNone, ObjClass, DispatchVirtual, ParamKeyword},
		{"javascript", OverloadNone, ObjDuck, DispatchVirtual, ParamVariadicAny},
		{"typescript", OverloadNone, ObjClass, DispatchVirtual, ParamDefault},
	}
	for _, c := range checks {
		t.Run(c.lang, func(t *testing.T) {
			tr := Of(c.lang)
			if tr.Overloading != c.overload {
				t.Errorf("%s Overloading = %d, want %d", c.lang, tr.Overloading, c.overload)
			}
			if tr.ObjectSystem != c.object {
				t.Errorf("%s ObjectSystem = %d, want %d", c.lang, tr.ObjectSystem, c.object)
			}
			if tr.Dispatch != c.dispatch {
				t.Errorf("%s Dispatch = %d, want %d", c.lang, tr.Dispatch, c.dispatch)
			}
			if tr.ParamPassing != c.param {
				t.Errorf("%s ParamPassing = %d, want %d", c.lang, tr.ParamPassing, c.param)
			}
		})
	}
}

func TestOfUnknown(t *testing.T) {
	tr := Of("unknown")
	if tr.Overloading != OverloadNone || tr.ObjectSystem != ObjNone || tr.Dispatch != DispatchStatic {
		t.Errorf("unknown lang should return zero-value Traits, got %+v", tr)
	}
}

func TestSupportsOverloading(t *testing.T) {
	tests := []struct {
		lang string
		want bool
	}{
		{"c", false}, {"rust", false}, {"go", false},
		{"python", false}, {"javascript", false}, {"ruby", false},
		{"typescript", false}, {"dart", false}, {"php", false},
		{"java", true}, {"cpp", true}, {"csharp", true},
		{"kotlin", true}, {"scala", true}, {"groovy", true},
	}
	for _, tt := range tests {
		got := SupportsOverloading(tt.lang)
		if got != tt.want {
			t.Errorf("SupportsOverloading(%q) = %v, want %v", tt.lang, got, tt.want)
		}
	}
}

func TestParamMatch(t *testing.T) {
	type args struct {
		callArgs      int
		declParams    int
		declVariadic  bool
		lang          string
	}
	tests := []struct {
		name string
		args args
		want ParamMatchResult
	}{
		// Go: VariadicSuffix
		{"Go exact", args{2, 2, false, "go"}, ParamMatchExact},
		{"Go variadic call", args{3, 2, true, "go"}, ParamMatchVariadic},
		{"Go variadic min", args{1, 2, true, "go"}, ParamMatchExact}, // fixed=1, callArgs=1
		{"Go no variadic mismatch", args{3, 2, false, "go"}, ParamMismatch},

		// C: Fixed
		{"C exact", args{2, 2, false, "c"}, ParamMatchExact},
		{"C mismatch", args{3, 2, false, "c"}, ParamMismatch},

		// Rust: Fixed
		{"Rust exact", args{1, 1, false, "rust"}, ParamMatchExact},
		{"Rust mismatch", args{2, 1, false, "rust"}, ParamMismatch},

		// Java: VariadicSuffix
		{"Java exact", args{2, 2, false, "java"}, ParamMatchExact},
		{"Java variadic", args{3, 2, true, "java"}, ParamMatchVariadic},
		{"Java variadic min", args{1, 2, true, "java"}, ParamMatchExact}, // fixed=1, callArgs=1

		// TypeScript: Default
		{"TS exact", args{2, 2, false, "typescript"}, ParamMatchExact},
		{"TS less", args{1, 2, false, "typescript"}, ParamMatchExact},
		{"TS more", args{3, 2, false, "typescript"}, ParamMismatch},

		// C++: Mixed (with default params)
		{"Cpp mixed less", args{1, 2, false, "cpp"}, ParamMatchExact},  // default param
		{"Cpp mixed exact", args{2, 2, false, "cpp"}, ParamMatchExact},
		{"Cpp mixed more", args{3, 2, false, "cpp"}, ParamMismatch},    // no variadic
		{"Cpp variadic", args{3, 2, true, "cpp"}, ParamMatchVariadic},

		// Python: Keyword/VariadicAny
		{"Python exact", args{2, 2, false, "python"}, ParamMatchExact},
		{"Python any count", args{5, 2, false, "python"}, ParamMatchExact},

		// JavaScript: VariadicAny
		{"JS exact", args{2, 2, false, "javascript"}, ParamMatchExact},
		{"JS any count", args{5, 2, false, "javascript"}, ParamMatchExact},

		// Scala: Mixed
		{"Scala mixed less", args{1, 2, false, "scala"}, ParamMatchExact},
		{"Scala variadic", args{3, 2, true, "scala"}, ParamMatchVariadic},

		// Kotlin: Mixed
		{"Kotlin mixed less", args{1, 2, false, "kotlin"}, ParamMatchExact},
		{"Kotlin variadic", args{3, 2, true, "kotlin"}, ParamMatchVariadic},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParamMatch(tt.args.callArgs, tt.args.declParams, tt.args.declVariadic, tt.args.lang)
			if got != tt.want {
				t.Errorf("ParamMatch(%d, %d, %v, %q) = %d, want %d",
					tt.args.callArgs, tt.args.declParams, tt.args.declVariadic, tt.args.lang, got, tt.want)
			}
		})
	}
}

func TestParamMatchUnknownCallArgs(t *testing.T) {
	// When callArgs <= 0, it should always return ParamMatchExact (skip check)
	for _, lang := range []string{"c", "go", "java", "python", "cpp", "rust"} {
		got := ParamMatch(0, 3, false, lang)
		if got != ParamMatchExact {
			t.Errorf("ParamMatch(0, 3, false, %q) = %d, want ParamMatchExact", lang, got)
		}
	}
}

func TestLanguageOfFile(t *testing.T) {
	tests := []struct {
		path string
		want ID
	}{
		{"main.go", Go},
		{"src/main.go", Go},
		{"C:\\project\\main.go", Go},
		{"App.java", Java},
		{"index.js", JavaScript},
		{"component.tsx", TypeScript},
		{"main.py", Python},
		{"lib.rb", Ruby},
		{"mod.rs", Rust},
		{"main.c", C},
		{"header.h", C},
		{"main.cpp", Cpp},
		{"main.cc", Cpp},
		{"header.hpp", Cpp},
		{"Program.cs", CSharp},
		{"main.dart", Dart},
		{"Main.kt", Kotlin},
		{"main.kts", Kotlin},
		{"index.php", PHP},
		{"Main.scala", Scala},
		{"Script.groovy", Groovy},
		{"main.swift", Swift},
		{"main.zig", Zig},
		{"unknown.xyz", ""},
		{"Makefile", ""},
	}
	for _, tt := range tests {
		got := LanguageOfFile(tt.path)
		if got != tt.want {
			t.Errorf("LanguageOfFile(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestIsVariadic(t *testing.T) {
	tests := []struct {
		name string
		meta map[string]any
		want bool
	}{
		{"nil meta", nil, false},
		{"empty meta", map[string]any{}, false},
		{"go variadic", map[string]any{"variadic": true}, true},
		{"go non-variadic", map[string]any{"variadic": false}, false},
		{"cpp variadic", map[string]any{"cpp_variadic": true}, true},
		{"cpp non-variadic", map[string]any{"cpp_variadic": false}, false},
		{"other key", map[string]any{"other": true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsVariadic(tt.meta)
			if got != tt.want {
				t.Errorf("IsVariadic(%v) = %v, want %v", tt.meta, got, tt.want)
			}
		})
	}
}

type testEdge struct{ kind string }

func (e testEdge) Kind() string { return e.kind }

func TestFilterCandidatesByParam(t *testing.T) {
	edgeOf := func(k string) testEdge { return testEdge{kind: k} }

	edgesFor := func(n int) func(string) []EdgeCounter {
		return func(id string) []EdgeCounter {
			switch id {
			case "funcA":
				out := make([]EdgeCounter, n)
				for i := 0; i < n; i++ {
					out[i] = edgeOf("param_of")
				}
				return out
			case "funcB":
				out := make([]EdgeCounter, n+1)
				for i := 0; i < n+1; i++ {
					out[i] = edgeOf("param_of")
				}
				return out
			default:
				return nil
			}
		}
	}
	allVariadicFalse := func(string) bool { return false }

	t.Run("go exact match", func(t *testing.T) {
		candidates := []string{"funcA", "funcB"} // 2 params, 3 params
		result := FilterCandidatesByParam(candidates, 2, "go",
			edgesFor(2), allVariadicFalse)
		// Go ParamReject: callArgs 2 != declParams 3 => funcB excluded
		if len(result.Matched) != 1 || result.Matched[0] != "funcA" {
			t.Errorf("expected funcA matched only, got %v", result.Matched)
		}
		if result.MismatchCount != 1 {
			t.Errorf("expected 1 mismatch, got %d", result.MismatchCount)
		}
	})

	t.Run("go variadic match", func(t *testing.T) {
		candidates := []string{"funcA"} // 2 params
		// Mark funcA as variadic: declParams=2, variadic => fixed=1, callArgs=2 => variadic match
		result := FilterCandidatesByParam(candidates, 2, "go",
			edgesFor(2), func(string) bool { return true })
		if len(result.Matched) != 1 {
			t.Errorf("expected 1 matched, got %d", len(result.Matched))
		}
	})

	t.Run("skip when callArgs unknown", func(t *testing.T) {
		candidates := []string{"funcA", "funcB"}
		result := FilterCandidatesByParam(candidates, 0, "go",
			edgesFor(2), allVariadicFalse)
		if len(result.Matched) != 2 {
			t.Errorf("expected all candidates preserved, got %d", len(result.Matched))
		}
	})
}

func TestClassifyCall(t *testing.T) {
	tests := []struct {
		name            string
		lang            string
		methodName      string
		hasReceiverType bool
		wantStrategy    ResolveStrategy
		wantInterface   bool
	}{
		{"C static", "c", "foo", true, ResolveNormal, false},
		{"Rust trait", "rust", "bar", true, ResolveNormal, false}, // DispatchStatic
		{"Go interface", "go", "Run", true, ResolveReceiverType, true},
		{"Java virtual", "java", "run", true, ResolveReceiverType, false},
		{"JS duck", "javascript", "push", true, ResolveBuiltin, false},
		{"TS method", "typescript", "then", true, ResolveBuiltin, false},
		{"Python builtin", "python", "append", true, ResolveBuiltin, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyCall(tt.lang, tt.methodName, tt.hasReceiverType)
			if got.ResolveStrategy != tt.wantStrategy {
				t.Errorf("ClassifyCall(%q, %q, %v).ResolveStrategy = %d, want %d",
					tt.lang, tt.methodName, tt.hasReceiverType, got.ResolveStrategy, tt.wantStrategy)
			}
			if got.IsInterfaceDispatch != tt.wantInterface {
				t.Errorf("ClassifyCall().IsInterfaceDispatch = %v, want %v",
					got.IsInterfaceDispatch, tt.wantInterface)
			}
		})
	}
}
