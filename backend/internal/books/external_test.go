package books

import (
	"context"
	"errors"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/gramedia"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"strings"
	"testing"
)

type search struct {
	calls int
	err   error
}

func (g *search) Search(ctx context.Context, q string, n int, stock bool) ([]gramedia.Product, error) {
	g.calls++
	return []gramedia.Product{
		{Title: "Laskar Pelangi", Author: "Andrea Hirata", URL: "https://www.gramedia.com/products/old"},
		{Title: "Laskar Pelangi", Author: "Someone else", InStock: true, URL: "https://www.gramedia.com/products/wrong"},
		{Title: "Laskar Pelangi Edition", Author: "Andrea Hirata", InStock: true, URL: "https://www.gramedia.com/products/new"},
	}, g.err
}
func TestStoreMatch(t *testing.T) {
	f := setup(t)
	f.admin(t)
	g := &search{}
	f.s.Store = g
	testdb.Check(t, f.call("POST", "/api/books", book), 201)
	w := f.call("GET", "/api/books/1/store-listing", "")
	testdb.Check(t, w, 200)
	if g.calls != 1 || !strings.Contains(w.Body.String(), "/products/new") {
		t.Fatal(w.Body.String())
	}
}
func TestLookup(t *testing.T) {
	f := setup(t)
	f.admin(t)
	g := &search{err: errors.New("offline")}
	f.s.Store = g
	testdb.Check(t, f.call("GET", "/api/books/lookup?q=x", ""), 400)
	w := f.call("GET", "/api/books/lookup?q=Test", "")
	testdb.Check(t, w, 200)
	if g.calls != 1 || !strings.Contains(w.Body.String(), `"available":false`) || !strings.Contains(w.Body.String(), `"results":[]`) {
		t.Fatal(w.Body.String())
	}
}
