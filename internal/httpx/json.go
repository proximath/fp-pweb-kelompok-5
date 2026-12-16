package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Problem struct {
	Status  int               `json:"-"`
	Message string            `json:"error"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (p *Problem) Error() string       { return p.Message }
func Err(status int, msg string) error { return &Problem{status, msg, nil} }
func Invalid(fields map[string]string) error {
	return &Problem{400, "Check the highlighted fields.", fields}
}
func Field(key, msg string) error { return Invalid(map[string]string{key: msg}) }
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if status != 204 {
		_ = json.NewEncoder(w).Encode(v)
	}
}
func Error(w http.ResponseWriter, status int, message string, fields map[string]string) {
	JSON(w, status, Problem{status, message, fields})
}
func Fail(w http.ResponseWriter, e error) {
	var p *Problem
	if errors.As(e, &p) {
		JSON(w, p.Status, p)
		return
	}
	Error(w, 500, "Something went wrong. Please try again.", nil)
}

type Handler func(http.ResponseWriter, *http.Request) error

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if e := h(w, r); e != nil {
		Fail(w, e)
	}
}
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	var large *http.MaxBytesError
	if errors.As(e, &large) {
		return Err(413, "The request is too large.")
	}
	bad := Err(400, "Send a valid JSON object.")
	if e != nil {
		return bad
	}
	if dst == nil {
		if len(b) > 0 {
			return bad
		}
		return nil
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	b = bytes.TrimSpace(b)
	if kind != "application/json" || len(b) == 0 || b[0] != '{' || !utf8.Valid(b) {
		return bad
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		return bad
	}
	return nil
}
func ID(s string) (uint64, error) {
	v, e := strconv.ParseUint(s, 10, 64)
	if e != nil || v == 0 {
		return 0, Err(400, "Use a positive ID.")
	}
	return v, nil
}
func Page(r *http.Request) (int, error) {
	s := r.URL.Query().Get("page")
	if s == "" {
		return 1, nil
	}
	n, e := strconv.Atoi(s)
	if e != nil || n < 1 || n > 1<<30 {
		return 0, Field("page", "Use a positive page number.")
	}
	return n, nil
}
func Text(s string, min, max int) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	return n >= min && n <= max
}
func IP(r *http.Request) string { host, _, _ := net.SplitHostPort(r.RemoteAddr); return host }
func Location(w http.ResponseWriter, kind string, id uint64) {
	w.Header().Set("Location", fmt.Sprintf("/api/%s/%d", kind, id))
}
