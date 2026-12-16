package books

import (
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/reviews"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
	"os"
	"strings"
	"testing"
)

func TestPages(t *testing.T) {
	f := setup(t)
	renderer, e := web.NewRenderer(os.DirFS("../../../frontend/templates"))
	if e != nil {
		t.Fatal(e)
	}
	f.s.RegisterPages(f.m, renderer, &reviews.Service{DB: f.db, Auth: f.s.Auth})
	testdb.Check(t, testdb.Call(f.m, nil, "GET", "/", ""), 302)
	testdb.Check(t, testdb.Call(f.m, nil, "GET", "/books", ""), 302)
	testdb.Check(t, f.call("GET", "/admin/books", ""), 403)
	f.admin(t)
	testdb.Exec(t, f.db, `INSERT INTO books(title,synopsis) VALUES('Title','<script>bad()</script>');INSERT INTO book_authors VALUES(1,1)`)
	testdb.Apply(t, f.db, "000004_reviews", "up")
	testdb.Loans(t, f.db)
	f.s.HasReviews = true
	for _, p := range []string{"/", "/books", "/admin/books", "/admin/books/new", "/admin/books/1/edit", "/books/1"} {
		w := f.call("GET", p, "")
		testdb.Check(t, w, 200)
		body := w.Body.String()
		active := `aria-current="page" href="/">Catalog`
		if strings.HasPrefix(p, "/admin/") {
			active = `class="nav-link dropdown-toggle active"`
		}
		if strings.Count(body, "<main ") != 1 || !strings.Contains(body, `data-logout`) || !strings.Contains(body, `/static/js/api.js`) || !strings.Contains(body, active) {
			t.Errorf("%s: missing shared layout or active navigation", p)
		}
		if strings.Contains(w.Body.String(), "<script>bad") || strings.Contains(w.Body.String(), `id="review-form"`) {
			t.Error(p)
		}
	}
	testdb.Exec(t, f.db, `INSERT INTO loans(user_id,book_id,status) VALUES(1,1,'returned')`)
	w := f.call("GET", "/books/1", "")
	testdb.Check(t, w, 200)
	for _, s := range []string{"&lt;script&gt;", `id="review-form"`, `/static/js/book.js`} {
		if !strings.Contains(w.Body.String(), s) {
			t.Error(s)
		}
	}
}
