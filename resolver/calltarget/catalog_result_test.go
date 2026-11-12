package calltarget

import (
	"testing"

	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/parser/basetypes"
)

// TestMethodResultIdentity verifies exact method identity and await carrier metadata.
func TestMethodResultIdentity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, language, pkg, receiver, method string
		want                                  bool
	}{
		{"http client", "csharp", "System.Net.Http", "HttpClient", "GetAsync", true},
		{"wrong package", "csharp", "Example.Http", "HttpClient", "GetAsync", false},
		{"wrong receiver", "csharp", "System.Net.Http", "OtherClient", "GetAsync", false},
		{"wrong method", "csharp", "System.Net.Http", "HttpClient", "OtherAsync", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := lookupMethodResultAPI(test.language, test.pkg, test.receiver, test.method)
			if ok != test.want {
				t.Fatalf("lookupMethodResultAPI() found = %v, want %v", ok, test.want)
			}
			if ok && (len(got.returnTypes) != 1 || got.returnTypes[0] != "Task<HttpResponseMessage>" || got.awaitedReturnType != "HttpResponseMessage" || got.moduleClass != basetypes.ModuleStandardLibrary) {
				t.Fatalf("unexpected method result: %#v", got)
			}
		})
	}
}

// TestCatalogFactoryReturnConsumption exercises actual catalog adapters across direct, generic and projected signatures.
func TestCatalogFactoryReturnConsumption(t *testing.T) {
	for _, test := range []struct {
		name, language, pkg, function, receiver, method, field, wantPkg, wantType string
		awaited, succeeded                                                        bool
	}{
		{"go pointer", basetypes.LanguageGo, "compress/gzip", "NewReader", "", "Close", "", "compress/gzip", "Reader", false, false},
		{"java generic", basetypes.LanguageJava, "java.net.http", "send", "HttpClient", "body", "", "java.net.http", "HttpResponse", false, false},
		{"csharp awaited", basetypes.LanguageCSharp, "System.Net.Http", "GetAsync", "HttpClient", "ReadAsStringAsync", "Content", "System.Net.Http", "HttpContent", true, false},
		{"csharp missing await", basetypes.LanguageCSharp, "System.Net.Http", "GetAsync", "HttpClient", "ReadAsStringAsync", "Content", "", "", false, false},
		{"rust success", basetypes.LanguageRust, "reqwest::blocking", "get", "", "text", "", "reqwest::blocking", "Response", false, true},
		{"rust no success", basetypes.LanguageRust, "reqwest::blocking", "get", "", "text", "", "", "", false, false},
		{"rust awaited success", basetypes.LanguageRust, "reqwest", "get", "", "text", "", "reqwest", "Response", true, true},
		{"rust missing await", basetypes.LanguageRust, "reqwest", "get", "", "text", "", "", "", false, true},
		{"javascript await", basetypes.LanguageJavaScript, "web", "fetch", "", "text", "", "web", "Response", true, false},
		{"typescript await", basetypes.LanguageTypeScript, "web", "fetch", "", "text", "", "web", "Response", true, false},
		{"javascript missing await", basetypes.LanguageJavaScript, "web", "fetch", "", "text", "", "", "", false, false},
		{"python direct", basetypes.LanguagePython, "requests", "get", "", "json", "", "requests", "Response", false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			binding := callresolution.FactoryBindingFact{Identity: "value", Line: 1, Awaited: test.awaited, Succeeded: test.succeeded,
				Callee: callresolution.FactoryCallee{Language: test.language, PackagePath: test.pkg, Name: test.function, ReceiverType: test.receiver}}
			got := callresolution.InferFactoryReceiver(callresolution.FactoryReceiverRequest{Bindings: []callresolution.FactoryBindingFact{binding}, MethodName: test.method, FieldName: test.field, Catalog: factoryCatalogAdapter{}})
			want := callresolution.FactoryReceiverResult{PackagePath: test.wantPkg, ReceiverType: test.wantType}
			if got != want {
				t.Fatalf("InferFactoryReceiver() = %+v, want %+v", got, want)
			}
		})
	}
}
