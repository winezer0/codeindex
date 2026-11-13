package httpapi

import (
	"testing"
)

func TestPublicWebErrorTextHidesIndexImplementationDetails(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "stale contract",
			input: `open code index: sqlite analysis contract for scope "scope" is stale; rebuild required`,
			want:  "code index requires rebuild",
		},
		{
			name:  "incremental failure",
			input: "incremental update failed; rebuild required: parser details",
			want:  "incremental update failed",
		},
		{
			name:  "unavailable index",
			input: "open code index: sqlite database is malformed",
			want:  "code index unavailable",
		},
		{
			name:  "unregistered scope",
			input: `index project: dbgen: index failed: scope "scope" is not registered`,
			want:  "code index requires rebuild",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := PublicErrorText(test.input); got != test.want {
				t.Fatalf("publicWebErrorText() = %q, want %q", got, test.want)
			}
		})
	}
}
