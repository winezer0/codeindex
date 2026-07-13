package routeguard

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
)

func TestIsHTTPPath(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{"standard HTTP", "/api/users", true},
		{"root path", "/", true},
		{"REST param braces", "/users/{id}", true},
		{"REST param colon", "/orders/:id", true},
		{"with query string", "/search?q=test", true},
		{"file path passwd", "/etc/passwd", false},
		{"file extension js", "/static/main.js", false},
		{"directory trailing slash", "/var/log/", false},
		{"absolute windows", `C:\Windows`, false},
		{"relative path", "../config", false},
		{"dot relative", "./static/img", false},
		{"empty string", "", false},
		{"whitespace only", "   ", false},
		{"file url", "file:///etc", false},
		{"ftp url", "ftp://server", false},
		{"absolute usr", "/usr/local/bin", false},
		{"absolute home", "/home/user", false},
		{"dotfile", "/.env", false},
		{"health endpoint", "/health", true},
		{"api version v1", "/api/v1/users", true},
		{"open endpoint", "/openapi.json", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsHTTPPath(tt.input)
			if got != tt.want {
				t.Errorf("IsHTTPPath(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestIsHTTPPathWithConfidence(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		threshold float64
		wantAbove bool
	}{
		{"standard high confidence", "/api/users", 0.8, true},
		{"root high confidence", "/", 0.9, true},
		{"file zero confidence", "/etc/passwd", 0.0, false},
		{"api version medium confidence", "/api/v1.0/users", 0.5, true},
		{"relative zero confidence", "../config", 0.0, false},
		{"directory zero confidence", "/var/log/", 0.0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := IsHTTPPathWithConfidence(tt.input)
			if tt.wantAbove && conf < tt.threshold {
				t.Errorf("IsHTTPPathWithConfidence(%q) = %f, want >= %f", tt.input, conf, tt.threshold)
			}
			if !tt.wantAbove && conf > tt.threshold {
				t.Errorf("IsHTTPPathWithConfidence(%q) = %f, want <= %f", tt.input, conf, tt.threshold)
			}
		})
	}
}

func TestFilterHTTPPaths(t *testing.T) {
	input := []contracts2.Contract{
		{ID: "1", Meta: map[string]any{"path": "/api/users"}},
		{ID: "2", Meta: map[string]any{"path": "/etc/passwd"}},
		{ID: "3", Meta: map[string]any{"path": "/"}},
		{ID: "4", Meta: map[string]any{"path": "/static/main.js"}},
		{ID: "5", Meta: map[string]any{"path": "/health"}},
		{ID: "6", Meta: map[string]any{"path": "file:///etc/hosts"}},
		{ID: "7", Meta: map[string]any{"other": "no path key"}},
		{ID: "8", Meta: map[string]any{"path": "/api/v1.0/users"}},
	}

	kept, removed := FilterHTTPPaths(input)

	if removed != 3 {
		t.Errorf("removed = %d, want 3", removed)
	}
	if len(kept) != 5 {
		t.Errorf("kept count = %d, want 5", len(kept))
	}

	expectedKept := map[string]bool{
		"1": true, "3": true, "5": true, "7": true, "8": true,
	}
	for _, c := range kept {
		if !expectedKept[c.ID] {
			t.Errorf("unexpected kept contract ID: %s", c.ID)
		}
	}
}

func TestShouldFilter(t *testing.T) {
	tests := []struct {
		name string
		meta map[string]any
		want bool
	}{
		{"http path not filtered", map[string]any{"path": "/api/users"}, false},
		{"config path filtered", map[string]any{"path": "/etc/passwd"}, true},
		{"no path key not filtered", map[string]any{"other": "value"}, false},
		{"file ext filtered", map[string]any{"path": "/static/app.js"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := contracts2.Contract{Meta: tt.meta}
			got := ShouldFilter(c)
			if got != tt.want {
				t.Errorf("ShouldFilter() = %v, want %v", got, tt.want)
			}
		})
	}
}
