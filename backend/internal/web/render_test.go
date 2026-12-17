package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFiles() fstest.MapFS {
	return fstest.MapFS{
		"layout.html":          {Data: []byte(`{{define "layout"}}<title>{{.Title}}</title>{{template "navbar" .}}<main>{{template "content" .}}</main>{{end}}`)},
		"partials/navbar.html": {Data: []byte(`{{define "navbar"}}<nav>{{with .Viewer}}{{.Name}}{{if .IsAdmin}} <a href="/admin/books">Admin</a>{{end}}{{else}}<a href="/login">Log in</a>{{end}}</nav>{{end}}`)},
		"pages/hello.html":     {Data: []byte(`{{define "content"}}<p>{{.Data}}</p>{{end}}`)},
		"pages/broken.html":    {Data: []byte(`{{define "content"}}<p>before</p>{{.Data.Missing}}{{end}}`)},
	}
}

func newTestRenderer(t *testing.T) *Renderer {
	t.Helper()
	r, err := NewRenderer(testFiles())
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	return r
}

func TestRenderWrapsPageInLayout(t *testing.T) {
	r := newTestRenderer(t)
	rec := httptest.NewRecorder()

	r.Render(rec, http.StatusOK, "hello", Page{Title: "Catalog", Data: "Welcome"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	body := rec.Body.String()
	for _, want := range []string{"<title>Catalog</title>", "<main><p>Welcome</p></main>"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q:\n%s", want, body)
		}
	}
}

func TestRenderKeepsStatus(t *testing.T) {
	r := newTestRenderer(t)
	rec := httptest.NewRecorder()

	r.Render(rec, http.StatusNotFound, "hello", Page{})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestRenderEscapesData(t *testing.T) {
	r := newTestRenderer(t)
	rec := httptest.NewRecorder()

	r.Render(rec, http.StatusOK, "hello", Page{Data: `<script>alert(1)</script>`})

	body := rec.Body.String()
	if strings.Contains(body, "<script>") {
		t.Fatalf("data was not escaped:\n%s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("escaped data missing:\n%s", body)
	}
}

func TestRenderNavbarByViewer(t *testing.T) {
	r := newTestRenderer(t)
	tests := []struct {
		name    string
		viewer  *Viewer
		want    []string
		notWant []string
	}{
		{"logged out", nil, []string{`href="/login"`}, []string{"/admin/books"}},
		{"member", &Viewer{Name: "Ayu", Role: "member"}, []string{"Ayu"}, []string{"/admin/books", `href="/login"`}},
		{"admin", &Viewer{Name: "Dewi", Role: "admin"}, []string{"Dewi", "/admin/books"}, []string{`href="/login"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.Render(rec, http.StatusOK, "hello", Page{Viewer: tt.viewer})
			body := rec.Body.String()
			for _, s := range tt.want {
				if !strings.Contains(body, s) {
					t.Errorf("body missing %q:\n%s", s, body)
				}
			}
			for _, s := range tt.notWant {
				if strings.Contains(body, s) {
					t.Errorf("body should not contain %q:\n%s", s, body)
				}
			}
		})
	}
}

func TestRenderUnknownPage(t *testing.T) {
	r := newTestRenderer(t)
	rec := httptest.NewRecorder()

	r.Render(rec, http.StatusOK, "missing", Page{})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestRenderFailureSendsNoPartialPage(t *testing.T) {
	r := newTestRenderer(t)
	rec := httptest.NewRecorder()

	r.Render(rec, http.StatusOK, "broken", Page{Data: "not a struct"})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "before") || strings.Contains(body, "<title>") {
		t.Errorf("partial page was sent:\n%s", body)
	}
	if !strings.Contains(body, "Something went wrong") {
		t.Errorf("failure message missing:\n%s", body)
	}
}

func TestNewRendererReportsBadTemplate(t *testing.T) {
	files := testFiles()
	files["pages/bad.html"] = &fstest.MapFile{Data: []byte(`{{define "content"}}{{if}}{{end}}`)}

	if _, err := NewRenderer(files); err == nil {
		t.Fatal("NewRenderer accepted a broken template")
	}
}

func TestDate(t *testing.T) {
	for in, want := range map[string]string{"2026-12-23": "23 Dec 2026", "2027-01-05": "5 Jan 2027", "soon": "soon", "": ""} {
		if got := Date(in); got != want {
			t.Errorf("Date(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDateInTemplates(t *testing.T) {
	due := "2026-12-23"
	files := fstest.MapFS{
		"layout.html":     {Data: []byte(`{{define "layout"}}{{template "content" .}}{{end}}`)},
		"partials/x.html": {Data: []byte(`{{define "x"}}{{end}}`)},
		"pages/due.html":  {Data: []byte(`{{define "content"}}Due {{date .Data}}{{end}}`)},
	}
	r, err := NewRenderer(files)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.Render(w, 200, "due", Page{Data: &due})
	if w.Body.String() != "Due 23 Dec 2026" {
		t.Errorf("body = %q", w.Body.String())
	}
}
