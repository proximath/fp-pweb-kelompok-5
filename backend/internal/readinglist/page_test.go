package readinglist

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
)

func TestReadingListPage(t *testing.T) {
	f := setupAPI(t)
	renderer, err := web.NewRenderer(os.DirFS("../../../frontend/templates"))
	if err != nil {
		t.Fatal(err)
	}
	f.s.RegisterPages(f.mux, renderer)
	ayu := f.signUp(t, "ayu")
	one := addBook(t, f.db, "Bumi <Manusia>", "Pramoedya Ananta Toer")
	two := addBook(t, f.db, "Sapiens")
	testdb.Exec(t, f.db, `UPDATE books SET stock_available = 0 WHERE id = ?`, two)
	testdb.Exec(t, f.db, `INSERT INTO reading_list_items (user_id, book_id, status) VALUES (1, ?, 'want_to_read'), (1, ?, 'read')`, one, two)

	w := f.call(nil, "GET", "/reading-list", "")
	if w.Code != http.StatusSeeOther && w.Code != http.StatusFound {
		t.Fatalf("logged out: %d", w.Code)
	}

	w = f.call(ayu, "GET", "/reading-list", "")
	testdb.Check(t, w, 200)
	body := w.Body.String()
	for _, want := range []string{"Bumi &lt;Manusia&gt;", "Pramoedya Ananta Toer", ">Available<", `data-current="want_to_read"`, `value="want_to_read" selected`, "/static/js/reading-list.js", `id="recommendations" hidden`} {
		if !strings.Contains(body, want) {
			t.Errorf("want_to_read tab is missing %q", want)
		}
	}
	if strings.Contains(body, "Sapiens") {
		t.Error("a read book shows on the want_to_read tab")
	}

	body = f.call(ayu, "GET", "/reading-list?status=read", "").Body.String()
	if !strings.Contains(body, "Sapiens") || !strings.Contains(body, "All copies on loan") {
		t.Error("read tab is wrong")
	}
	body = f.call(ayu, "GET", "/reading-list?status=reading", "").Body.String()
	if !strings.Contains(body, "Nothing under “Reading”") {
		t.Error("empty state missing")
	}
	testdb.Check(t, f.call(ayu, "GET", "/reading-list?status=lost", ""), 400)
}
