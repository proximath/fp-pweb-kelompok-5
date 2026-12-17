package books

import (
	"html"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/reviews"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
)

func TestCatalogPagination(t *testing.T) {
	f := setup(t)
	renderer, err := web.NewRenderer(os.DirFS("../../../frontend/templates"))
	if err != nil {
		t.Fatal(err)
	}
	f.s.RegisterPages(f.m, renderer, nil)
	for range 21 {
		testdb.Exec(t, f.db, `INSERT INTO books(title) VALUES('Cats & Dogs')`)
	}
	testdb.Exec(t, f.db, `INSERT INTO books(title,stock_available) VALUES('Cats & Dogs',0)`)
	w := f.call("GET", "/?q=Cats+%26+Dogs&available=true&sort=newest&page=2", "")
	testdb.Check(t, w, 200)
	for _, want := range []string{"Showing 11–20 of 21", `href="?available=true&page=3&q=Cats+%26+Dogs&sort=newest"`, `aria-label="Page 2" aria-current="page"`} {
		if !strings.Contains(html.UnescapeString(w.Body.String()), want) {
			t.Errorf("missing %s", want)
		}
	}
	w = f.call("GET", "/?page=3", "")
	if !strings.Contains(w.Body.String(), "Showing 21–22 of 22") {
		t.Error("partial page range")
	}
	w = f.call("GET", "/?q=absent", "")
	if !strings.Contains(w.Body.String(), "No books found") || strings.Contains(w.Body.String(), "Showing 1–0") {
		t.Error("empty results")
	}
}

func TestCatalogPageWindow(t *testing.T) {
	v := View{Books: Page{Page: 50, Total: 1000, PerPage: 10}}
	v.paginate(httptest.NewRequest("GET", "/?page=50", nil), 50, 1000)
	var labels []string
	for _, link := range v.Pages {
		labels = append(labels, link.Label)
	}
	if strings.Join(labels, ",") != "1,…,49,50,51,…,100" {
		t.Fatal(labels)
	}
}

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
	testdb.Exec(t, f.db, `INSERT INTO books(title,isbn,synopsis) VALUES('Title','9789793062792','<script>bad()</script>');INSERT INTO book_authors VALUES(1,1)`)
	testdb.Apply(t, f.db, "000004_reviews", "up")
	testdb.Loans(t, f.db)
	f.s.HasReviews = true
	for _, p := range []string{"/", "/books", "/admin/books", "/admin/books/new", "/admin/books/1/edit", "/books/1"} {
		w := f.call("GET", p, "")
		testdb.Check(t, w, 200)
		body := w.Body.String()
		if p == "/admin/books" && (!strings.Contains(body, "9789793062792") || !strings.Contains(body, "<table")) {
			t.Error("missing ISBN in management table")
		}
		if p == "/admin/books/1/edit" && (!strings.Contains(body, "<dialog") || !strings.Contains(body, `value="9789793062792"`)) {
			t.Error("edit dialog missing existing ISBN")
		}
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
	if strings.Count(w.Body.String(), `type="radio" name="rating"`) != 5 {
		t.Error("expected five rating options for a borrower")
	}
	for _, s := range []string{"&lt;script&gt;", `id="review-form"`, `/static/js/book.js`} {
		if !strings.Contains(w.Body.String(), s) {
			t.Error(s)
		}
	}
}
