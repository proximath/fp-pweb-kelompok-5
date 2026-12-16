package books

import (
	"github.com/proximath/fp-pweb-kelompok-5/internal/reviews"
	"github.com/proximath/fp-pweb-kelompok-5/internal/testdb"
	"html/template"
	"io"
	"strings"
	"testing"
)

func TestPages(t *testing.T) {
	f := setup(t)
	tmpl, e := template.New("fixture").Parse(`{{define "loan_box"}}Borrow controls{{end}}`)
	if e != nil {
		t.Fatal(e)
	}
	tmpl, e = tmpl.ParseGlob("../../templates/*.html")
	if e != nil {
		t.Fatal(e)
	}
	f.s.RegisterPages(f.m, func(w io.Writer, name string, data View) error { return tmpl.ExecuteTemplate(w, name, data) }, &reviews.Service{DB: f.db, Auth: f.s.Auth})
	testdb.Check(t, testdb.Call(f.m, nil, "GET", "/books", ""), 302)
	testdb.Check(t, f.call("GET", "/admin/books", ""), 403)
	f.admin(t)
	testdb.Exec(t, f.db, `INSERT INTO books(title,synopsis) VALUES('Title','<script>bad()</script>');INSERT INTO book_authors VALUES(1,1)`)
	testdb.Apply(t, f.db, "000004_reviews", "up")
	testdb.Loans(t, f.db)
	f.s.HasReviews = true
	for _, p := range []string{"/books", "/admin/books", "/admin/books/new", "/admin/books/1/edit", "/books/1"} {
		w := f.call("GET", p, "")
		testdb.Check(t, w, 200)
		if strings.Contains(w.Body.String(), "<script>bad") || strings.Contains(w.Body.String(), `id="review-form"`) {
			t.Error(p)
		}
	}
	testdb.Exec(t, f.db, `INSERT INTO loans(user_id,book_id,status) VALUES(1,1,'returned')`)
	w := f.call("GET", "/books/1", "")
	testdb.Check(t, w, 200)
	for _, s := range []string{"&lt;script&gt;", `id="review-form"`, "Borrow controls"} {
		if !strings.Contains(w.Body.String(), s) {
			t.Error(s)
		}
	}
}
