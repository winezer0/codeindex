package contracts2

import (
	"reflect"
	"testing"
)

// --- TestNormalizeHTTPPathWithParams_Braces ---

// TestNormalizeHTTPPathWithParams_Braces 验证花括号参数提取。
func TestNormalizeHTTPPathWithParams_Braces(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		wantNorm     string
		wantParams   []string
	}{
		{
			name:       "single param",
			path:       "/users/{id}",
			wantNorm:   "/users/{p1}",
			wantParams: []string{"id"},
		},
		{
			name:       "multiple params",
			path:       "/users/{id}/posts/{pid}",
			wantNorm:   "/users/{p1}/posts/{p2}",
			wantParams: []string{"id", "pid"},
		},
		{
			name:       "consecutive params",
			path:       "/{org}/{repo}",
			wantNorm:   "/{p1}/{p2}",
			wantParams: []string{"org", "repo"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			norm, params := NormalizeHTTPPathWithParams(tt.path)
			if norm != tt.wantNorm {
				t.Errorf("normalized = %q, want %q", norm, tt.wantNorm)
			}
			if !reflect.DeepEqual(params, tt.wantParams) {
				t.Errorf("params = %v, want %v", params, tt.wantParams)
			}
		})
	}
}

// --- TestNormalizeHTTPPathWithParams_ColonPrefix ---

// TestNormalizeHTTPPathWithParams_ColonPrefix 验证冒号前缀参数提取。
func TestNormalizeHTTPPathWithParams_ColonPrefix(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantNorm   string
		wantParams []string
	}{
		{
			name:       "single colon param",
			path:       "/users/:id",
			wantNorm:   "/users/{p1}",
			wantParams: []string{"id"},
		},
		{
			name:       "multiple colon params",
			path:       "/users/:uid/posts/:pid",
			wantNorm:   "/users/{p1}/posts/{p2}",
			wantParams: []string{"uid", "pid"},
		},
		{
			name:       "colon at end",
			path:       "/users/:id/",
			wantNorm:   "/users/{p1}",
			wantParams: []string{"id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			norm, params := NormalizeHTTPPathWithParams(tt.path)
			if norm != tt.wantNorm {
				t.Errorf("normalized = %q, want %q", norm, tt.wantNorm)
			}
			if !reflect.DeepEqual(params, tt.wantParams) {
				t.Errorf("params = %v, want %v", params, tt.wantParams)
			}
		})
	}
}

// --- TestNormalizeHTTPPathWithParams_AngleBracket ---

// TestNormalizeHTTPPathWithParams_AngleBracket 验证尖括号参数提取。
func TestNormalizeHTTPPathWithParams_AngleBracket(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantNorm   string
		wantParams []string
	}{
		{
			name:       "typed angle bracket param",
			path:       "/users/<int:id>",
			wantNorm:   "/users/{p1}",
			wantParams: []string{"id"},
		},
		{
			name:       "string type angle bracket",
			path:       "/items/<string:name>",
			wantNorm:   "/items/{p1}",
			wantParams: []string{"name"},
		},
		{
			name:       "no colon in angle bracket",
			path:       "/items/<slug>",
			wantNorm:   "/items/{p1}",
			wantParams: []string{"slug"},
		},
		{
			name:       "multiple angle bracket params",
			path:       "/users/<int:uid>/posts/<int:pid>",
			wantNorm:   "/users/{p1}/posts/{p2}",
			wantParams: []string{"uid", "pid"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			norm, params := NormalizeHTTPPathWithParams(tt.path)
			if norm != tt.wantNorm {
				t.Errorf("normalized = %q, want %q", norm, tt.wantNorm)
			}
			if !reflect.DeepEqual(params, tt.wantParams) {
				t.Errorf("params = %v, want %v", params, tt.wantParams)
			}
		})
	}
}

// --- TestNormalizeHTTPPathWithParams_NoParams ---

// TestNormalizeHTTPPathWithParams_NoParams 验证无参数路径。
func TestNormalizeHTTPPathWithParams_NoParams(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantNorm   string
		wantParams []string
	}{
		{
			name:       "simple path",
			path:       "/users",
			wantNorm:   "/users",
			wantParams: nil,
		},
		{
			name:       "root path",
			path:       "/",
			wantNorm:   "/",
			wantParams: nil,
		},
		{
			name:       "empty string",
			path:       "",
			wantNorm:   "/",
			wantParams: nil,
		},
		{
			name:       "full URL preserved",
			path:       "https://api.example.com/users",
			wantNorm:   "https://api.example.com/users",
			wantParams: nil,
		},
		{
			name:       "trailing slash removed",
			path:       "/users/",
			wantNorm:   "/users",
			wantParams: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			norm, params := NormalizeHTTPPathWithParams(tt.path)
			if norm != tt.wantNorm {
				t.Errorf("normalized = %q, want %q", norm, tt.wantNorm)
			}
			if !reflect.DeepEqual(params, tt.wantParams) {
				t.Errorf("params = %v, want %v", params, tt.wantParams)
			}
		})
	}
}

// --- TestNormalizeHTTPPathWithParams_MultipleParams ---

// TestNormalizeHTTPPathWithParams_MultipleParams 验证混合参数风格和多参数场景。
func TestNormalizeHTTPPathWithParams_MultipleParams(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantNorm   string
		wantParams []string
	}{
		{
			name:       "mixed param styles (braces and colons not mixed in one path, just braces)",
			path:       "/users/{userId}/posts/{postId}/comments/{commentId}",
			wantNorm:   "/users/{p1}/posts/{p2}/comments/{p3}",
			wantParams: []string{"userId", "postId", "commentId"},
		},
		{
			name:       "path with dots and params",
			path:       "/api/v1/files/{name}.{ext}",
			wantNorm:   "/api/v1/files/{p1}.{p2}",
			wantParams: []string{"name", "ext"},
		},
		{
			name:       "no leading slash gets one added",
			path:       "users/{id}",
			wantNorm:   "/users/{p1}",
			wantParams: []string{"id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			norm, params := NormalizeHTTPPathWithParams(tt.path)
			if norm != tt.wantNorm {
				t.Errorf("normalized = %q, want %q", norm, tt.wantNorm)
			}
			if !reflect.DeepEqual(params, tt.wantParams) {
				t.Errorf("params = %v, want %v", params, tt.wantParams)
			}
		})
	}
}
