package readinglist

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/gramedia"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
)

type fakeStore struct {
	calls    []string
	products []gramedia.Product
	err      error
}

func (f *fakeStore) Search(_ context.Context, q string, size int, inStock bool) ([]gramedia.Product, error) {
	f.calls = append(f.calls, "search:"+q)
	if size != 20 || !inStock {
		return nil, errors.New("wrong search parameters")
	}
	return f.products, f.err
}

func (f *fakeStore) BestSellers(_ context.Context, size int) ([]gramedia.Product, error) {
	f.calls = append(f.calls, "best-sellers")
	if size != 5 {
		return nil, errors.New("wrong size")
	}
	return f.products, f.err
}

func product(title, author string) gramedia.Product {
	p := gramedia.Product{Title: title, Author: author, URL: "https://www.gramedia.com/products/" + strings.ReplaceAll(strings.ToLower(title), " ", "-")}
	p.Price.Current = 99000
	p.Price.Currency = "IDR"
	return p
}

func TestRecommendByAuthor(t *testing.T) {
	db := testDB(t)
	ayu := addUser(t, db, "ayu")
	laskar := addBook(t, db, "Laskar Pelangi", "Andrea Hirata")
	edensor := addBook(t, db, "Edensor", "Andrea Hirata")
	sapiens := addBook(t, db, "Sapiens", "Yuval Noah Harari")
	testdb.Exec(t, db, `INSERT INTO reading_list_items (user_id, book_id) VALUES (?, ?), (?, ?)`, ayu, laskar, ayu, sapiens)
	testdb.Exec(t, db, `INSERT INTO loans (user_id, book_id, due_date, status) VALUES (?, ?, CURDATE(), 'returned')`, ayu, edensor)

	store := &fakeStore{products: []gramedia.Product{
		product("Laskar Pelangi (Edisi Baru)", "Andrea Hirata"),
		product("Sang Pemimpi", "Andrea Hirata"),
		product("Cara Membaca Andrea Hirata", "Someone Else"),
		product("EDENSOR - Cover Baru", "ANDREA HIRATA"),
		product("Maryamah Karpov", "Andrea Hirata"),
		product("Ayah", "Andrea Hirata"),
		product("Guru Aini", "Andrea Hirata"),
		product("Orang-Orang Biasa", "Andrea Hirata"),
		product("Buku Besar Peminum Kopi", "Andrea Hirata"),
	}}
	s := &Service{DB: db, Store: store}

	r, err := s.Recommend(context.Background(), ayu)
	if err != nil {
		t.Fatalf("Recommend: %v", err)
	}
	if len(store.calls) != 1 || store.calls[0] != "search:Andrea Hirata" {
		t.Errorf("calls = %v, want one search for the top author", store.calls)
	}
	titles := []string{}
	for _, it := range r.Items {
		titles = append(titles, it.Title)
	}
	if !r.Available || r.Basis != "author" || r.Author != "Andrea Hirata" || strings.Join(titles, ";") != "Sang Pemimpi;Maryamah Karpov;Ayah;Guru Aini;Orang-Orang Biasa" {
		t.Errorf("got %+v (%v)", r, titles)
	}
	if r.Items[0].Price != 99000 || r.Items[0].Currency != "IDR" || r.Items[0].URL == nil {
		t.Errorf("item = %+v", r.Items[0])
	}
}

func TestRecommendTieGoesToMostRecent(t *testing.T) {
	db := testDB(t)
	ayu := addUser(t, db, "ayu")
	older := addBook(t, db, "Bumi Manusia", "Pramoedya Ananta Toer")
	newer := addBook(t, db, "Cantik Itu Luka", "Eka Kurniawan")
	testdb.Exec(t, db, `INSERT INTO reading_list_items (user_id, book_id, updated_at) VALUES (?, ?, NOW() - INTERVAL 3 DAY), (?, ?, NOW())`, ayu, older, ayu, newer)

	store := &fakeStore{products: []gramedia.Product{product("Lelaki Harimau", "Eka Kurniawan")}}
	r, _ := (&Service{DB: db, Store: store}).Recommend(context.Background(), ayu)
	if r.Author != "Eka Kurniawan" {
		t.Errorf("author = %q, want the most recent one", r.Author)
	}
}

func TestRecommendBestSellersAndFallbacks(t *testing.T) {
	db := testDB(t)
	ayu := addUser(t, db, "ayu")

	store := &fakeStore{products: []gramedia.Product{product("Atomic Habits", "James Clear")}}
	r, err := (&Service{DB: db, Store: store}).Recommend(context.Background(), ayu)
	if err != nil || !r.Available || r.Basis != "best_sellers" || r.Author != "" || len(r.Items) != 1 || len(store.calls) != 1 || store.calls[0] != "best-sellers" {
		t.Errorf("new member: %+v, %v, calls %v", r, err, store.calls)
	}

	down := &fakeStore{err: errors.New("Gramedia unavailable")}
	if r, err := (&Service{DB: db, Store: down}).Recommend(context.Background(), ayu); err != nil || r.Available || r.Items != nil {
		t.Errorf("Gramedia down: %+v, %v", r, err)
	}

	book := addBook(t, db, "Laskar Pelangi", "Andrea Hirata")
	testdb.Exec(t, db, `INSERT INTO reading_list_items (user_id, book_id) VALUES (?, ?)`, ayu, book)
	onlyOwned := &fakeStore{products: []gramedia.Product{product("Laskar Pelangi", "Andrea Hirata")}}
	if r, _ := (&Service{DB: db, Store: onlyOwned}).Recommend(context.Background(), ayu); r.Available {
		t.Errorf("nothing left after filtering: %+v", r)
	}

	if r, err := (&Service{DB: db}).Recommend(context.Background(), ayu); err != nil || r.Available {
		t.Errorf("no store: %+v, %v", r, err)
	}
}

func TestAPIRecommendations(t *testing.T) {
	f := setupAPI(t)
	f.s.Store = &fakeStore{err: errors.New("down")}
	ayu := f.signUp(t, "ayu")

	testdb.Check(t, f.call(nil, "GET", "/api/reading-list/recommendations", ""), 401)
	w := f.call(ayu, "GET", "/api/reading-list/recommendations", "")
	testdb.Check(t, w, 200)
	if strings.TrimSpace(w.Body.String()) != `{"available":false}` {
		t.Errorf("body = %s", w.Body.String())
	}
}
