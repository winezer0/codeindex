package callablepolicy

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestEvaluateVisibility(t *testing.T) {
	tests := []struct {
		name      string
		call      CallContext
		candidate CallableFacts
		want      Compatibility
	}{
		{name: "public", candidate: CallableFacts{Visibility: basetypes.VisibilityPublic}, want: Compatible},
		{name: "private same owner", call: CallContext{CallerOwner: "A"}, candidate: CallableFacts{Visibility: basetypes.VisibilityPrivate, Owner: "A"}, want: Compatible},
		{name: "private other owner", call: CallContext{CallerOwner: "A"}, candidate: CallableFacts{Visibility: basetypes.VisibilityPrivate, Owner: "B"}, want: Rejected},
		{name: "private unknown owner", candidate: CallableFacts{Visibility: basetypes.VisibilityPrivate, Owner: "B"}, want: Indeterminate},
		{name: "python underscore is advisory", call: CallContext{CallerOwner: "A"}, candidate: CallableFacts{Language: basetypes.LanguagePython, Visibility: basetypes.VisibilityPrivate, Owner: "B"}, want: Compatible},
		{name: "protected subtype", call: CallContext{CallerSubtype: OptionalBool{Known: true, Value: true}}, candidate: CallableFacts{Visibility: basetypes.VisibilityProtected, Owner: "B"}, want: Compatible},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Evaluate(tt.call, tt.candidate).Compatibility; got != tt.want {
				t.Fatalf("Evaluate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEvaluateDispatch(t *testing.T) {
	call := CallContext{StaticDispatch: OptionalBool{Known: true, Value: true}}
	candidate := CallableFacts{Static: OptionalBool{Known: true, Value: false}}
	if got := Evaluate(call, candidate).Compatibility; got != Rejected {
		t.Fatalf("Evaluate() = %v, want rejected", got)
	}
}

func TestEvaluateAccessBoundaries(t *testing.T) {
	tests := []struct {
		name     string
		call     CallContext
		boundary basetypes.AccessBoundaryFact
		want     Compatibility
	}{
		{name: "same package", call: CallContext{CallerPackage: "pkg"}, boundary: basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopePackage, Identity: "pkg"}, want: Compatible},
		{name: "cross module", call: CallContext{CallerModule: "client"}, boundary: basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeModule, Identity: "service"}, want: Rejected},
		{name: "friend project", call: CallContext{CallerProject: "tests"}, boundary: basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeProject, Identity: "service", Grants: []basetypes.AccessGrant{{Identity: "tests", Origin: basetypes.AccessGrantOriginDeclaration}}}, want: Compatible},
		{name: "same project subtree", call: CallContext{CallerProject: "project", CallerFile: "app/client/main.go"}, boundary: basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeDirectorySubtree, Identity: "project", Root: "app"}, want: Compatible},
		{name: "sibling prefix rejected", call: CallContext{CallerProject: "project", CallerFile: "app2/main.go"}, boundary: basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeDirectorySubtree, Identity: "project", Root: "app"}, want: Rejected},
		{name: "cross project rejected", call: CallContext{CallerProject: "other", CallerFile: "app/client/main.go"}, boundary: basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeDirectorySubtree, Identity: "project", Root: "app"}, want: Rejected},
		{name: "missing caller path", call: CallContext{CallerProject: "project"}, boundary: basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeDirectorySubtree, Identity: "project", Root: "app"}, want: Indeterminate},
		{name: "invalid boundary", boundary: basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeInvalid}, want: Indeterminate},
		{name: "empty scope", boundary: basetypes.AccessBoundaryFact{}, want: Indeterminate},
		{name: "unknown scope", boundary: basetypes.AccessBoundaryFact{Scope: "future_scope"}, want: Indeterminate},
		{name: "missing identity", call: CallContext{CallerProject: "project"}, boundary: basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeAssembly}, want: Indeterminate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			candidate := CallableFacts{AccessBoundaries: []basetypes.AccessBoundaryFact{tt.boundary}}
			if got := Evaluate(tt.call, candidate).Compatibility; got != tt.want {
				t.Fatalf("Evaluate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEvaluateRejectedConstraintOutranksIndeterminate(t *testing.T) {
	call := CallContext{CallerOwner: "Client", StaticDispatch: OptionalBool{Known: true, Value: true}}
	candidate := CallableFacts{
		Language: basetypes.LanguageJava, Owner: "Service",
		Visibility: basetypes.VisibilityProtected,
		Static:     OptionalBool{Known: true, Value: false},
	}
	decision := Evaluate(call, candidate)
	if decision.Compatibility != Rejected || decision.Reason != ReasonStaticDispatchConflict {
		t.Fatalf("Evaluate() = %#v, want static rejection", decision)
	}
}

func TestEvaluateCSharpCompoundVisibility(t *testing.T) {
	candidate := CallableFacts{Language: basetypes.LanguageCSharp, Owner: "Base", Unit: "namespace", Assembly: "assembly"}
	tests := []struct {
		name       string
		visibility string
		call       CallContext
		want       Compatibility
	}{
		{name: "protected internal same assembly", visibility: basetypes.VisibilityProtectedInternal, call: CallContext{CallerAssembly: "assembly", CallerSubtype: OptionalBool{Known: true}}, want: Compatible},
		{name: "protected internal subtype", visibility: basetypes.VisibilityProtectedInternal, call: CallContext{CallerAssembly: "other", CallerSubtype: OptionalBool{Known: true, Value: true}}, want: Compatible},
		{name: "private protected requires assembly", visibility: basetypes.VisibilityPrivateProtected, call: CallContext{CallerAssembly: "other", CallerSubtype: OptionalBool{Known: true, Value: true}}, want: Rejected},
		{name: "private protected requires subtype", visibility: basetypes.VisibilityPrivateProtected, call: CallContext{CallerAssembly: "assembly", CallerSubtype: OptionalBool{Known: true}}, want: Rejected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			candidate.Visibility = tt.visibility
			if got := Evaluate(tt.call, candidate).Compatibility; got != tt.want {
				t.Fatalf("Evaluate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEvaluateBoundaryAndExportBranches(t *testing.T) {
	tests := []struct {
		name      string
		call      CallContext
		candidate CallableFacts
		want      Compatibility
	}{
		{name: "package same", call: CallContext{CallerPackage: "pkg"}, candidate: CallableFacts{Visibility: basetypes.VisibilityPublic, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopePackage, Identity: "pkg"}}}, want: Compatible},
		{name: "package conflict", call: CallContext{CallerPackage: "a"}, candidate: CallableFacts{Visibility: basetypes.VisibilityPublic, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopePackage, Identity: "b"}}}, want: Rejected},
		{name: "internal unknown", candidate: CallableFacts{Visibility: basetypes.VisibilityPublic, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeProject, Identity: "unit"}}}, want: Indeterminate},
		{name: "raw package modifier lacks boundary", candidate: CallableFacts{Visibility: basetypes.VisibilityPackage, Package: "pkg"}, want: Indeterminate},
		{name: "protected same owner", call: CallContext{CallerOwner: "A"}, candidate: CallableFacts{Visibility: basetypes.VisibilityProtected, Owner: "A"}, want: Compatible},
		{name: "java protected same package", call: CallContext{Language: basetypes.LanguageJava, CallerPackage: "pkg"}, candidate: CallableFacts{Language: basetypes.LanguageJava, Visibility: basetypes.VisibilityProtected, Owner: "A", Package: "pkg"}, want: Compatible},
		{name: "csharp protected same namespace non subtype", call: CallContext{Language: basetypes.LanguageCSharp, CallerPackage: "pkg", CallerSubtype: OptionalBool{Known: true}}, candidate: CallableFacts{Language: basetypes.LanguageCSharp, Visibility: basetypes.VisibilityProtected, Owner: "A", Package: "pkg"}, want: Rejected},
		{name: "kotlin protected same package non subtype", call: CallContext{Language: basetypes.LanguageKotlin, CallerPackage: "pkg", CallerSubtype: OptionalBool{Known: true}}, candidate: CallableFacts{Language: basetypes.LanguageKotlin, Visibility: basetypes.VisibilityProtected, Owner: "A", Package: "pkg"}, want: Rejected},
		{name: "php protected same namespace non subtype", call: CallContext{Language: basetypes.LanguagePHP, CallerPackage: "pkg", CallerSubtype: OptionalBool{Known: true}}, candidate: CallableFacts{Language: basetypes.LanguagePHP, Visibility: basetypes.VisibilityProtected, Owner: "A", Package: "pkg"}, want: Rejected},
		{name: "protected non subtype", call: CallContext{CallerSubtype: OptionalBool{Known: true}}, candidate: CallableFacts{Visibility: basetypes.VisibilityProtected, Owner: "A"}, want: Rejected},
		{name: "unknown visibility", candidate: CallableFacts{Visibility: "friend"}, want: Indeterminate},
		{name: "cpp member unknown caller", candidate: CallableFacts{Language: basetypes.LanguageCpp, Visibility: basetypes.VisibilityPrivate, Owner: "Service"}, want: Indeterminate},
		{name: "cpp member friend", call: CallContext{CallerOwner: "scope::Helper"}, candidate: CallableFacts{Language: basetypes.LanguageCpp, Visibility: basetypes.VisibilityPrivate, Owner: "scope::Service", FriendOwners: []string{"Helper"}}, want: Compatible},
		{name: "cpp file private conflict", call: CallContext{CallerFile: "b.cpp"}, candidate: CallableFacts{Language: basetypes.LanguageCpp, Visibility: basetypes.VisibilityPublic, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeFile, Identity: "a.cpp"}}}, want: Rejected},
		{name: "rust module boundary", call: CallContext{CallerProject: "project", CallerFile: "src/api/client.rs"}, candidate: CallableFacts{Language: basetypes.LanguageRust, Visibility: basetypes.VisibilityPublic, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeDirectorySubtree, Identity: "project", Root: "src/api"}}}, want: Compatible},
		{name: "c file private same", call: CallContext{CallerFile: "a.c"}, candidate: CallableFacts{Language: basetypes.LanguageC, Visibility: basetypes.VisibilityPublic, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeFile, Identity: "a.c"}}}, want: Compatible},
		{name: "js unexported same module", call: CallContext{CallerModule: "a"}, candidate: CallableFacts{Language: basetypes.LanguageJavaScript, Visibility: basetypes.VisibilityPublic, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeModule, Identity: "a"}}}, want: Compatible},
		{name: "js unexported cross module", call: CallContext{CallerModule: "b"}, candidate: CallableFacts{Language: basetypes.LanguageJavaScript, Visibility: basetypes.VisibilityPublic, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeModule, Identity: "a"}}}, want: Rejected},
		{name: "constructor match", call: CallContext{Constructor: OptionalBool{Known: true, Value: true}}, candidate: CallableFacts{Constructor: OptionalBool{Known: true, Value: true}}, want: Compatible},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Evaluate(tt.call, tt.candidate).Compatibility; got != tt.want {
				t.Fatalf("Evaluate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func BenchmarkEvaluate(b *testing.B) {
	call := CallContext{CallerOwner: "Client", CallerPackage: "client", CallerUnit: "app", CallerSubtype: OptionalBool{Known: true}}
	candidate := CallableFacts{Language: basetypes.LanguageJava, Owner: "Service", Package: "service", Unit: "app", Visibility: basetypes.VisibilityProtected}
	b.ReportAllocs()
	for index := 0; index < b.N; index++ {
		_ = Evaluate(call, candidate)
	}
}
