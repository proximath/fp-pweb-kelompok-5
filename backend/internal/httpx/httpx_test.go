package httpx

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestLimits(t *testing.T) {
	for body, want := range map[string]int{`{"id":1}`: 400, `{} {}`: 400, `null`: 400, strings.Repeat(" ", 1<<20) + "{}": 413, `{}`: 200} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		if e := Decode(w, r, &struct{}{}); e != nil {
			Fail(w, e)
		}
		if w.Code != want {
			t.Errorf("got %d want %d", w.Code, want)
		}
	}
}
