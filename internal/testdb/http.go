package testdb

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func Call(h http.Handler, cookies []*http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		r.AddCookie(c)
		if c.Name == "csrf_token" {
			r.Header.Set("X-CSRF-Token", c.Value)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func Check(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("got %d want %d: %s", w.Code, status, w.Body.String())
	}
}
func Register(t *testing.T, h http.Handler) []*http.Cookie {
	t.Helper()
	w := Call(h, nil, "POST", "/api/auth/register", `{"name":"Reader","email":"Reader@example.org","password":"MyPass123"}`)
	Check(t, w, 201)
	return w.Result().Cookies()
}
