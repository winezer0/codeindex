package django_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/django"
	"github.com/winezer0/parser/basetypes"
)

func TestDjangoExtractor_SupportedLanguages(t *testing.T) {
	ext := &django.DjangoExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "python" {
		t.Fatalf("expected [python], got %v", langs)
	}
}

func TestDjangoExtractor_PathSimple(t *testing.T) {
	src := []byte(`from django.urls import path
from . import views

urlpatterns = [
    path('admin/', admin.site.urls),
    path('api/users/', views.user_list),
    path('api/users/<int:id>/', views.user_detail),
    path('api/users/<str:slug>/', views.user_by_slug),
]
`)
	ext := &django.DjangoExtractor{}
	got := ext.Extract("urls.py", src, nil, nil)

	if len(got) < 3 {
		t.Fatalf("expected at least 3 contracts, got %d; details: %+v", len(got), got)
	}

	paths := map[string]string{}
	for _, c := range got {
		if p, ok := c.Meta["path"].(string); ok {
			paths[c.ID] = p
		}
	}

	// Check path normalization
	expected := map[string]bool{
		"/admin":              false,
		"/api/users":          false,
		"/api/users/{id}":     false,
		"/api/users/{slug}":   false,
	}
	for _, c := range got {
		if p, ok := c.Meta["path"].(string); ok {
			if _, exists := expected[p]; exists {
				expected[p] = true
			}
		}
	}
	for p, found := range expected {
		if !found {
			t.Errorf("expected path %q not found in results", p)
		}
	}

	// Check method defaults to GET
	for _, c := range got {
		if m, ok := c.Meta["method"].(string); ok && m != "GET" && m != "ANY" && m != "INCLUDE" {
			t.Errorf("unexpected method %q for contract %s", m, c.ID)
		}
	}
}

func TestDjangoExtractor_PathConverter(t *testing.T) {
	src := []byte(`from django.urls import path
from . import views

urlpatterns = [
    path('api/items/<int:pk>/', views.item_detail),
    path('api/items/<str:name>/', views.item_by_name),
    path('api/items/<slug:slug>/', views.item_by_slug),
]
`)
	ext := &django.DjangoExtractor{}
	got := ext.Extract("urls.py", src, nil, nil)

	if len(got) != 3 {
		t.Fatalf("expected 3 contracts, got %d; details: %+v", len(got), got)
	}

	converterPaths := map[string]string{}
	for _, c := range got {
		if p, ok := c.Meta["path"].(string); ok {
			converterPaths[p] = c.Meta["handler"].(string)
		}
	}

	expected := map[string]string{
		"/api/items/{pk}":   "views.item_detail",
		"/api/items/{name}": "views.item_by_name",
		"/api/items/{slug}": "views.item_by_slug",
	}
	for path, handler := range expected {
		if h, ok := converterPaths[path]; !ok {
			t.Errorf("expected path %q not found", path)
		} else if h != handler {
			t.Errorf("for path %q: handler = %q, want %q", path, h, handler)
		}
	}
}

func TestDjangoExtractor_RePath(t *testing.T) {
	src := []byte(`from django.urls import re_path
from . import views

urlpatterns = [
    re_path(r'^api/users/(?P<id>\d+)/$', views.user_detail),
    re_path(r'^articles/(?P<year>[0-9]{4})/$', views.year_archive),
]
`)
	ext := &django.DjangoExtractor{}
	got := ext.Extract("urls.py", src, nil, nil)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	regexPaths := map[string]string{}
	for _, c := range got {
		if p, ok := c.Meta["path"].(string); ok {
			regexPaths[p] = c.Meta["handler"].(string)
		}
	}

	expected := map[string]string{
		"/api/users/{id}":  "views.user_detail",
		"/articles/{year}": "views.year_archive",
	}
	for path, handler := range expected {
		if h, ok := regexPaths[path]; !ok {
			t.Errorf("expected path %q not found in results; got %v", path, regexPaths)
		} else if h != handler {
			t.Errorf("for path %q: handler = %q, want %q", path, h, handler)
		}
	}

	// Check confidence for re_path
	for _, c := range got {
		if c.Confidence != 0.85 {
			t.Errorf("re_path confidence = %v, want 0.85", c.Confidence)
		}
	}
}

func TestDjangoExtractor_ClassView(t *testing.T) {
	src := []byte(`from django.urls import path
from .views import ArticleView, UserView

urlpatterns = [
    path('api/articles/', ArticleView.as_view()),
    path('api/articles/<int:pk>/', ArticleView.as_view()),
]
`)
	ext := &django.DjangoExtractor{}
	got := ext.Extract("urls.py", src, nil, nil)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	for _, c := range got {
		if m, ok := c.Meta["method"].(string); ok && m != "ANY" {
			t.Errorf("class view method = %q, want ANY", m)
		}
		if h, ok := c.Meta["handler"].(string); ok && h != "ArticleView.as_view()" {
			t.Errorf("handler = %q, want ArticleView.as_view()", h)
		}
	}
}

func TestDjangoExtractor_Include(t *testing.T) {
	src := []byte(`from django.urls import path, include

urlpatterns = [
    path('api/v1/', include('users.urls')),
    path('blog/', include(('blog.urls', 'blog'))),
]
`)
	ext := &django.DjangoExtractor{}
	got := ext.Extract("urls.py", src, nil, nil)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	includes := map[string]bool{}
	for _, c := range got {
		if m, ok := c.Meta["method"].(string); ok && m == "INCLUDE" {
			if p, ok := c.Meta["path"].(string); ok {
				includes[p] = true
			}
		}
	}

	if !includes["/api/v1"] {
		t.Errorf("expected include path /api/v1 not found")
	}
	if !includes["/blog"] {
		t.Errorf("expected include path /blog not found")
	}
}

func TestDjangoExtractor_NoURLPatterns(t *testing.T) {
	src := []byte(`from django.http import HttpResponse

def index(request):
    return HttpResponse("Hello")
`)
	ext := &django.DjangoExtractor{}
	got := ext.Extract("views.py", src, nil, nil)

	if len(got) != 0 {
		t.Fatalf("expected 0 contracts for file without urlpatterns, got %d", len(got))
	}
}

func TestDjangoExtractor_ContractIDFormat(t *testing.T) {
	src := []byte(`from django.urls import path
from . import views

urlpatterns = [
    path('api/test/', views.test_view),
]
`)
	ext := &django.DjangoExtractor{}
	got := ext.Extract("urls.py", src, nil, nil)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d", len(got))
	}

	c := got[0]
	if c.Type != contracts2.ContractHTTP {
		t.Errorf("type = %v, want http", c.Type)
	}
	if c.Role != contracts2.RoleProvider {
		t.Errorf("role = %v, want provider", c.Role)
	}
	if c.ID == "" {
		t.Error("contract ID should not be empty")
	}
}

func TestDjangoExtractor_LanguageAndFramework(t *testing.T) {
	src := []byte(`from django.urls import path
from . import views

urlpatterns = [
    path('api/items/', views.item_list),
]
`)
	ext := &django.DjangoExtractor{}
	got := ext.Extract("urls.py", src, nil, nil)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d", len(got))
	}

	c := got[0]
	if lang, ok := c.Meta["language"].(string); !ok || lang != "python" {
		t.Errorf("language = %v, want python", c.Meta["language"])
	}
	if fw, ok := c.Meta["framework"].(string); !ok || fw != "django" {
		t.Errorf("framework = %v, want django", c.Meta["framework"])
	}
}

func TestDjangoExtractor_WithNodes(t *testing.T) {
	src := []byte(`from django.urls import path
from . import views

urlpatterns = [
    path('api/users/', views.user_list),
]
`)
	ext := &django.DjangoExtractor{}
	nodes := []*basetypes.Node{
		{
			ID:        "func_views_user_list",
			Name:      "user_list",
			FilePath:  "urls.py",
			StartLine: 2,
			EndLine:   4,
		},
	}
	got := ext.Extract("urls.py", src, nodes, nil)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d", len(got))
	}

	c := got[0]
	if c.SymbolID == "" {
		t.Logf("symbol_id is expected to match or be empty when no enclosing node found")
	}
	if c.FilePath != "urls.py" {
		t.Errorf("file_path = %q, want urls.py", c.FilePath)
	}
}
