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

func TestProjectAuthPages(t *testing.T) {
	r, err := NewRenderer(os.DirFS("../../../frontend/templates"))
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}

	tests := []struct {
		page  string
		title string
		want  []string
	}{
		{"login", "Log in", []string{
			"<title>Log in · Libra</title>",
			`id="login-form"`,
			`autocomplete="current-password"`,
			`data-error-for="email"`,
			`data-error-for="password"`,
			"data-form-error",
			`href="/register"`,
			`src="/static/js/login.js"`,
		}},
		{"register", "Create account", []string{
			"<title>Create account · Libra</title>",
			`id="register-form"`,
			`autocomplete="new-password"`,
			`data-error-for="name"`,
			`data-error-for="email"`,
			`data-error-for="password"`,
			"At least 8 characters.",
			"data-form-error",
			`href="/login"`,
			`src="/static/js/register.js"`,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.page, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.Render(rec, http.StatusOK, tt.page, Page{Title: tt.title, HideNavbar: true})

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			body := rec.Body.String()
			for _, s := range tt.want {
				if !strings.Contains(body, s) {
					t.Errorf("body missing %q", s)
				}
			}
			for _, s := range []string{"<nav", "libra-nav-wrap", "/static/js/nav.js"} {
				if strings.Contains(body, s) {
					t.Errorf("auth page should not contain %q", s)
				}
			}
		})
	}

	rec := httptest.NewRecorder()
	r.Render(rec, http.StatusNotFound, "not_found", Page{})
	if !strings.Contains(rec.Body.String(), "<nav") {
		t.Error("hiding the navbar on auth pages removed it from other pages")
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
