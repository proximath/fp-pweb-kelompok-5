package main

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
)

func TestPublicPages(t *testing.T) {
	mux := http.NewServeMux()
	_, err := registerFrontend(mux, os.DirFS("../../../frontend"))
	if err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{"/login": `id="login-form"`, "/register": `id="register-form"`, "/static/js/api.js": "const Libra", "/static/css/libra.css": "--libra-ink"} {
		w := testdb.Call(mux, nil, "GET", path, "")
		testdb.Check(t, w, 200)
		if !strings.Contains(w.Body.String(), content) || strings.Contains(w.Body.String(), "<nav") {
			t.Error(path)
		}
	}
	testdb.Check(t, testdb.Call(mux, nil, "GET", "/static/js/", ""), 404)
}
