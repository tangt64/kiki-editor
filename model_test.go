package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelReview(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "example") || !strings.Contains(string(body), "rewrite") || r.Header.Get("Authorization") != "Bearer dummy" {
			t.Error("request")
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"result"},"finish_reason":"stop"}]}`)
	}))
	defer server.Close()
	t.Setenv("KIKI_URL", server.URL)
	t.Setenv("KIKI_MODEL", "mock")
	t.Setenv("KIKI_KEY", "dummy")
	p := filepath.Join(t.TempDir(), "file")
	if e := os.WriteFile(p, []byte("example"), 0600); e != nil {
		t.Fatal(e)
	}
	s := session{Base: "example", path: p, generate: model}
	if e := s.act(request{"ask", "rewrite", 0}); e != nil {
		t.Fatal(e)
	}
	if v, _ := read(p); v != "example" || s.Draft != "result" {
		t.Fatal(v)
	}
	if e := s.act(request{"approve", "", 1}); e != nil {
		t.Fatal(e)
	}
	if v, _ := read(p); v != "result" {
		t.Fatal(v)
	}
}
