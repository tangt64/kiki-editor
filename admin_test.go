package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTrialAdmin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("KIKI_TRIAL_DIR", t.TempDir())
	file := filepath.Join(home, "demo.accounts.json")
	if err := betaAdmin(file, "add", "member", 1, strings.NewReader("member-password"), io.Discard); err != nil {
		t.Fatal(err)
	}
	g := newGateway("localhost", file)
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(rand.Text())))
	issue := func(until time.Time) {
		digest := fmt.Sprintf("%d %x", until.Unix(), sha256.Sum256([]byte(key)))
		if e := os.WriteFile(filepath.Join(home, ".dashboard"), []byte(digest), 0600); e != nil {
			t.Fatal(e)
		}
	}
	post := func(path, secret, origin, body string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "http://localhost"+path, strings.NewReader(body))
		r.Header.Set("X-Kiki", secret)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
		if strings.Contains(w.Body.String(), key) || strings.Contains(w.Body.String(), "Hash") || strings.Contains(w.Body.String(), home) {
			t.Fatal("secret or path returned")
		}
	}
	const status = `{"Action":"status"}`
	const pause = `{"Action":"pause","Confirmed":true}`
	token := "admin:" + key
	post("/api", token, g.origin, status, 403)
	issue(time.Now().Add(-time.Minute))
	post("/api", token, g.origin, status, 403)
	issue(time.Now().Add(time.Minute))
	post("/api", "admin:"+strings.Repeat("0", 64), g.origin, status, 403)
	post("/api", token, "", status, 403)
	post("/api", token, "https://elsewhere.example", status, 403)
	post("/api", token, g.origin, status, 200)
	post("/api", token, g.origin, `{"Action":"expire","User":"member","Confirmed":true}`, 404)
	post("/api", token, g.origin, `{"Action":"pause"}`, 400)
	post("/api", token, g.origin, pause, 200)
	post("/login", "login", g.origin, `{"IssueTrial":true}`, 503)
	post("/api", token, g.origin, `{"Action":"resume","Confirmed":true}`, 200)
	t.Setenv("KIKI_TRIAL_DIR", "")
	post("/api", token, g.origin, status, 403)
}
