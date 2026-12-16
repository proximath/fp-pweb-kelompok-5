package gramedia

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFallback(t *testing.T) {
	for _, bad := range []string{"timeout", "redirect", "error", "{}", "{", strings.Repeat(" ", 1<<20) + `{"results":[]}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch bad {
			case "timeout":
				<-r.Context().Done()
			case "redirect":
				http.Redirect(w, r, "/unsafe", 302)
			case "error":
				w.WriteHeader(502)
			default:
				io.WriteString(w, bad)
			}
		}))
		c := New()
		c.base = srv.URL
		c.http.Timeout = 100 * time.Millisecond
		if _, e := c.Search(context.Background(), "test", 5, false); e == nil {
			t.Error("accepted bad response")
		}
		srv.Close()
	}
}
func TestBestSellers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "Libra" || r.URL.Query().Get("type") != "book" || r.URL.Query().Get("in_stock") != "true" {
			t.Error(r.URL)
		}
		io.WriteString(w, `{"results":[{"title":"  B  ","url":"https://www.gramedia.com.evil/products/b","image":"https://cdn.gramedia.com.evil/b.jpg"}]}`)
	}))
	defer srv.Close()
	c := New()
	c.base = srv.URL
	items, e := c.BestSellers(context.Background(), 5)
	if e != nil || len(items) != 1 || items[0].Title != "B" || items[0].URL != "" || items[0].Image != nil {
		t.Fatal(items, e)
	}
}
