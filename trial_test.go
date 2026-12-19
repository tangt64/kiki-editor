package main

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTrialLifecycle(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "beta.accounts.json")
	if err := betaAdmin(file, "add", "member", 1, strings.NewReader("member-password"), io.Discard); err != nil {
		t.Fatal(err)
	}
	g := newGateway("localhost", file)
	_, before, _ := g.config()
	post := func(body, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://localhost/login", strings.NewReader(body))
		r.Header.Set("X-Kiki", "login")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	const issue = `{"IssueTrial":true}`
	t.Setenv("KIKI_TRIAL_DIR", "")
	if post(issue, g.origin).Code != 403 {
		t.Fatal("not opt-in")
	}
	t.Setenv("KIKI_TRIAL_DIR", t.TempDir())
	if post(issue, "").Code != 403 || post(issue, "https://other.example").Code != 403 {
		t.Fatal("origin")
	}
	w := post(issue, g.origin)
	var creds struct {
		User, Password, Project string
		Until                   time.Time
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &creds) != nil || time.Until(creds.Until) < 59*time.Minute || time.Until(creds.Until) > time.Hour {
		t.Fatal("issue")
	}
	if post(issue, g.origin).Code != 429 {
		t.Fatal("rate")
	}
	if _, after, _ := g.config(); before != after {
		t.Fatal("invitation changed")
	}
	tr := g.trials.lookup(creds.User)
	if tr == nil || tr.Hash == creds.Password {
		t.Fatal("credentials")
	}
	creds.Project = "demo"
	data, _ := json.Marshal(creds)
	var session struct {
		Key     string
		Expires time.Time
	}
	res := post(string(data), g.origin)
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &session) != nil || session.Expires.After(creds.Until) {
		t.Fatal("login")
	}
	g.mu.Lock()
	s := g.sessions[session.Key]
	g.mu.Unlock()
	if s == nil {
		t.Fatal("session")
	}
	defer s.cancel()
	if s.project.room(4<<20) != quotaFull {
		t.Fatal("trial quota not enforced")
	}
	for _, action := range []string{"ask", "run", "terminalAI", "build", "play"} {
		if s.permit(command{Action: action}) {
			t.Fatal(action)
		}
	}
	g.trials.expire(tr)
	if post(string(data), g.origin).Code != 401 {
		t.Fatal("expired login")
	}
	if _, e := os.Stat(tr.dir); e != nil {
		t.Fatal("removed while in use")
	}
	s.cancel()
	g.workers.Wait()
	if _, e := os.Stat(tr.dir); !os.IsNotExist(e) {
		t.Fatal("trial files retained")
	}
}
