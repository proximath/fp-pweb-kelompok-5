package user

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
)

func setupPages(t *testing.T) apiFixture {
	t.Helper()
	db := testDB(t)
	renderer, err := web.NewRenderer(os.DirFS("../../../frontend/templates"))
	if err != nil {
		t.Fatalf("templates: %v", err)
	}
	sessions := auth.New(db, []byte(strings.Repeat("x", 32)))
	mux := http.NewServeMux()
	sessions.RegisterRoutes(mux)
	s := &Service{DB: db, Auth: sessions}
	s.RegisterRoutes(mux)
	s.RegisterPages(mux, renderer)
	return apiFixture{db: db, mux: mux, reader: testdb.Register(t, mux)}
}

func TestProfilePage(t *testing.T) {
	f := setupPages(t)

	w := f.call(nil, "GET", "/profile", "")
	if w.Code != http.StatusSeeOther && w.Code != http.StatusFound {
		t.Fatalf("logged out: got %d, want a redirect", w.Code)
	}

	w = f.call(f.reader, "GET", "/profile", "")
	testdb.Check(t, w, 200)
	body := w.Body.String()
	for _, want := range []string{`value="Reader"`, `value="reader@example.org"`, ">Member</span>", "/static/js/profile.js"} {
		if !strings.Contains(body, want) {
			t.Errorf("profile page is missing %q", want)
		}
	}
	if strings.Contains(body, "/admin/users") {
		t.Error("member sees the admin menu")
	}
}
