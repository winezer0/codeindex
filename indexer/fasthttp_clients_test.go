package indexer_test

import "testing"

// TestFasthttpClientCandidates retains unknown client configuration and actual mutable response bindings.
// It remains enabled in short mode as a core low-miss and object-isolation gate.
func TestFasthttpClientCandidates(t *testing.T) {
	fixture := httpLanguageFixture{"fasthttp", []string{"fastClient", "hostClient", "fastDo", "hostDo", "packageDo"}}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) { checkHTTPLanguageBackend(t, fixture, backend) })
	}
}
