package calltarget

import (
	"testing"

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
			if ok && (got.returnType != "Task" || got.awaitedReturnType != "HttpResponseMessage" || got.moduleClass != basetypes.ModuleStandardLibrary) {
				t.Fatalf("unexpected method result: %#v", got)
			}
		})
	}
}
