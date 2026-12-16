package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestProjectTemplates(t *testing.T) {
	r, err := NewRenderer(os.DirFS("../../../frontend/templates"))
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}

	tests := []struct {
		name    string
		viewer  *Viewer
		want    []string
		notWant []string
	}{
		{"logged out", nil, []string{`href="/login"`, `href="/register"`}, []string{"/admin/", "/static/js/nav.js", "data-logout"}},
		{"member", &Viewer{Name: "Ayu <b>W</b>", Role: "member"}, []string{"Ayu &lt;b&gt;W&lt;/b&gt;", `href="/loans"`, "data-logout", "/static/js/nav.js"}, []string{"/admin/", "<b>W</b>"}},
		{"admin", &Viewer{Name: "Dewi", Role: "admin"}, []string{"/admin/books", "/admin/loans", "/admin/users"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.Render(rec, http.StatusNotFound, "not_found", Page{Title: "Not found", Viewer: tt.viewer})

			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", rec.Code)
			}
			body := rec.Body.String()
			for _, s := range append([]string{"<title>Not found · Libra</title>", "Page not found"}, tt.want...) {
				if !strings.Contains(body, s) {
					t.Errorf("body missing %q", s)
				}
			}
			for _, s := range tt.notWant {
				if strings.Contains(body, s) {
					t.Errorf("body should not contain %q", s)
				}
			}
		})
	}
}

func TestProjectLayoutHidesNavbar(t *testing.T) {
	r, err := NewRenderer(os.DirFS("../../../frontend/templates"))
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	rec := httptest.NewRecorder()

	r.Render(rec, http.StatusNotFound, "not_found", Page{HideNavbar: true, Viewer: &Viewer{Name: "Ayu", Role: "member"}})

	body := rec.Body.String()
	for _, s := range []string{"<nav", "libra-nav-wrap"} {
		if strings.Contains(body, s) {
			t.Errorf("body should not contain %q", s)
		}
	}
	if !strings.Contains(body, "Page not found") {
		t.Error("page content missing")
	}
}

func TestProjectNavbarMarksActivePage(t *testing.T) {
	r, err := NewRenderer(os.DirFS("../../../frontend/templates"))
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	rec := httptest.NewRecorder()

	r.Render(rec, http.StatusOK, "not_found", Page{Active: "loans", Viewer: &Viewer{Name: "Ayu", Role: "member"}})

	body := rec.Body.String()
	if !strings.Contains(body, `class="nav-link active" aria-current="page" href="/loans"`) {
		t.Errorf("My loans is not marked active:\n%s", body)
	}
	if strings.Count(body, `aria-current="page"`) != 1 {
		t.Errorf("want exactly one active link, got %d", strings.Count(body, `aria-current="page"`))
	}
}
