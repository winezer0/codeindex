package filebased

import (
	"testing"
)

func TestFileBasedExtractor(t *testing.T) {
	tests := []struct {
		name       string
		filePath   string
		wantPath   string
		wantMethod string
		wantFW     string
		wantEmpty  bool
	}{
		// Next.js App Router
		{"next-app-simple", "app/users/page.tsx", "/users", "GET", "next.js-app", false},
		{"next-app-dynamic", "app/users/[id]/page.tsx", "/users/{id}", "GET", "next.js-app", false},
		{"next-app-api", "app/api/users/route.ts", "/api/users", "ANY", "next.js-app", false},
		{"next-app-api-dynamic", "app/api/users/[id]/route.ts", "/api/users/{id}", "ANY", "next.js-app", false},
		{"next-app-group", "app/(group)/dashboard/page.tsx", "/dashboard", "GET", "next.js-app", false},
		{"next-app-catchall", "app/[...slug]/page.tsx", "/{**slug}", "GET", "next.js-app", false},
		{"next-app-opt-catchall", "app/[[...slug]]/page.tsx", "/{**slug}", "GET", "next.js-app", false},
		{"next-app-root", "app/page.tsx", "/", "GET", "next.js-app", false},

		// Next.js Pages Router
		{"next-pages-index", "pages/users/index.tsx", "/users", "GET", "next.js-pages", false},
		{"next-pages-dynamic", "pages/users/[id].tsx", "/users/{id}", "GET", "next.js-pages", false},
		{"next-pages-api", "pages/api/hello.ts", "/api/hello", "ANY", "next.js-pages", false},
		{"next-pages-api-dynamic", "pages/api/users/[id].ts", "/api/users/{id}", "ANY", "next.js-pages", false},
		{"next-pages-catchall", "pages/[...slug].tsx", "/{**slug}", "GET", "next.js-pages", false},
		{"next-pages-root", "pages/index.tsx", "/", "GET", "next.js-pages", false},

		// SvelteKit
		{"svelte-page", "src/routes/users/+page.svelte", "/users", "GET", "sveltekit", false},
		{"svelte-dynamic", "src/routes/users/[id]/+page.svelte", "/users/{id}", "GET", "sveltekit", false},
		{"svelte-server", "src/routes/api/+server.ts", "/api", "ANY", "sveltekit", false},
		{"svelte-root", "src/routes/+page.svelte", "/", "GET", "sveltekit", false},

		// Remix
		{"remix-page", "app/routes/users.tsx", "/users", "GET", "remix", false},
		{"remix-dynamic", "app/routes/users/$id.tsx", "/users/{id}", "GET", "remix", false},
		{"remix-api", "app/routes/api/users.tsx", "/api/users", "GET", "remix", false},
		{"remix-index", "app/routes/_index.tsx", "/", "GET", "remix", false},
		{"remix-splat", "app/routes/$.tsx", "/*", "GET", "remix", false},

		// Non-route files
		{"non-route", "src/utils/helper.tsx", "", "", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &FileBasedExtractor{}
			got := e.Extract(tt.filePath, nil, nil, nil)
			if tt.wantEmpty {
				if len(got) != 0 {
					t.Errorf("expected no contracts, got %d", len(got))
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("expected 1 contract, got %d", len(got))
			}
			c := got[0]
			if c.Meta["path"] != tt.wantPath {
				t.Errorf("path = %q, want %q", c.Meta["path"], tt.wantPath)
			}
			if c.Meta["method"] != tt.wantMethod {
				t.Errorf("method = %q, want %q", c.Meta["method"], tt.wantMethod)
			}
			if c.Meta["framework"] != tt.wantFW {
				t.Errorf("framework = %q, want %q", c.Meta["framework"], tt.wantFW)
			}
			if c.Type != "http" {
				t.Errorf("type = %q, want http", c.Type)
			}
			if c.Role != "provider" {
				t.Errorf("role = %q, want provider", c.Role)
			}
		})
	}
}

func TestFileBasedExtractor_SupportedLanguages(t *testing.T) {
	e := &FileBasedExtractor{}
	langs := e.SupportedLanguages()
	if len(langs) != 2 {
		t.Fatalf("expected 2 languages, got %d", len(langs))
	}
}

func TestFileBasedExtractor_DetectLang(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"test.ts", "typescript"},
		{"test.tsx", "typescript"},
		{"test.js", "javascript"},
		{"test.jsx", "javascript"},
		{"test.py", ""},
	}
	for _, tt := range tests {
		got := detectLang(tt.path)
		if got != tt.want {
			t.Errorf("detectLang(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}
