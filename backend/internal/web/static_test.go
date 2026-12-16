package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStatic(t *testing.T) {
	files := fstest.MapFS{
		"css/libra.css": {Data: []byte("body{color:#141414}")},
		"js/api.js":     {Data: []byte("window.Libra={}")},
	}
	handler := http.StripPrefix("/static/", Static(files))

	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
	}{
		{"css file", "/static/css/libra.css", http.StatusOK, "body{color:#141414}"},
		{"js file", "/static/js/api.js", http.StatusOK, "window.Libra={}"},
		{"missing file", "/static/js/nope.js", http.StatusNotFound, ""},
		{"folder listing", "/static/js/", http.StatusNotFound, ""},
		{"root listing", "/static/", http.StatusNotFound, ""},
		{"path escape", "/static/../go.mod", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" && !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
			if strings.Contains(rec.Body.String(), "api.js") && tt.wantStatus != http.StatusOK {
				t.Errorf("response lists files: %q", rec.Body.String())
			}
		})
	}
}
