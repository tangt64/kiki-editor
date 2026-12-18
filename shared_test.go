package main

import (
	"bytes"
	"encoding/json"
	"kiki-editor/internal/lab"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestContainerOrigin(t *testing.T) {
	for _, bad := range []string{"http://test.example", "https://user@test.example", "https://test.example/", "https://*.example", "https://", "https://example?q"} {
		if _, err := containerHost(bad); err == nil {
			t.Fatal(bad)
		}
	}
	for _, origin := range []string{"https://test.example", "http://127.0.0.1:8190"} {
		host, err := containerHost(origin)
		if err != nil {
			t.Fatal(err)
		}
		g := newGateway(host, "")
		g.origin = origin
		for from, want := range map[string]int{origin: 401, "https://other.example": 403} {
			req := httptest.NewRequest("POST", origin+"/identity", nil)
			req.Header.Set("Origin", from)
			req.Header.Set("X-Kiki", "test")
			rr := httptest.NewRecorder()
			g.ServeHTTP(rr, req)
			if rr.Code != want {
				t.Fatal(from, rr.Code)
			}
		}
	}
}
func TestSharedAccounts(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "test.accounts.json")
	cfg := sharedConfig{Minutes: 15, Accounts: map[string]account{}}
	pass := "temporary-test-password"
	for _, name := range []string{"author", "reader", "editor"} {
		root := filepath.Join(dir, name)
		if e := os.Mkdir(root, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(root, "demo.txt"), []byte(name), 0600); e != nil {
			t.Fatal(e)
		}
		actions := []lab.Action{lab.Read}
		if name != "reader" {
			actions = append(actions, lab.Propose)
		}
		if name == "author" {
			actions = append(actions, lab.Approve)
		}
		cfg.Accounts[name] = account{Hash: passwordKey(pass, "0123456789abcdefghij"+name), Projects: map[string]assignment{"same": {Root: root, Resource: name, Workspace: "workspace", Allow: actions}}}
	}
	if e := writeSettings(config, cfg); e != nil {
		t.Fatal(e)
	}
	g := newGateway("example.com", config)
	t.Cleanup(func() {
		g.mu.Lock()
		for _, s := range g.sessions {
			s.cancel()
		}
		g.mu.Unlock()
		g.workers.Wait()
	})
	req := func(path, key string, body any, code int) []byte {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", path, bytes.NewReader(data))
		r.Header.Set("X-Kiki", key)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s wanted %d, got %d", path, code, w.Code)
		}
		return w.Body.Bytes()
	}
	login := func(user string) string {
		var response struct{ Key string }
		if e := json.Unmarshal(req("/login", "login", map[string]string{"User": user, "Password": pass, "Project": "same"}, 200), &response); e != nil || response.Key == "" {
			t.Fatal("login", e)
		}
		return response.Key
	}
	req("/login", "login", map[string]string{"User": "reader", "Password": pass, "Project": "other"}, 401)
	a, b, c := login("author"), login("reader"), login("editor")
	req("/api", "invalid", command{Action: "state"}, 401)
	for _, key := range []string{a, b, c} {
		req("/api", key, command{Action: "read", Path: "../author/demo.txt"}, 409)
		for _, action := range []string{"repository", "profiles", "ask", "run", "terminalAI", "build", "lsp", "verify"} {
			req("/api", key, command{Action: action}, 403)
		}
		req("/terminal", key, nil, 403)
	}
	if !bytes.Contains(req("/api", b, command{Action: "read", Path: "demo.txt"}, 200), []byte("reader")) {
		t.Fatal("other user's workspace")
	}
	req("/api", b, command{Action: "edit"}, 403)
	req("/api", b, command{Action: "approve"}, 403)
	for _, name := range []string{"author", "editor"} {
		k := a
		if name == "editor" {
			k = c
		}
		req("/api", k, command{Action: "edit", Changes: []change{{"demo.txt", name, "changed"}}}, 200)
		req("/api", k, command{Action: "decide", Version: 1, Choice: "keep"}, 200)
		req("/api", k, command{Action: "final", Version: 2}, 200)
		req("/api", k, command{Action: "approve", Version: 3}, map[string]int{"author": 200, "editor": 403}[name])
		raw, e := os.ReadFile(filepath.Join(dir, name, "demo.txt"))
		if e != nil || (string(raw) == "changed") != (name == "author") {
			t.Fatal("approval boundary")
		}
	}
	g.mu.Lock()
	s := g.sessions[a]
	editor := g.sessions[c]
	g.mu.Unlock()
	if s.project.private == editor.project.private {
		t.Fatal("shared preferences")
	}
	evidence, e := os.ReadFile(filepath.Join(s.project.private, "approvals.jsonl"))
	if e != nil || !bytes.Contains(evidence, []byte("저장 완료")) || !bytes.Contains(evidence, []byte("author")) || bytes.Contains(evidence, []byte(a)) {
		t.Fatal("audit")
	}
	req("/logout", a, nil, 200)
	req("/api", a, command{Action: "read", Path: "demo.txt"}, 401)
	req("/terminal", a, nil, 401)
	expired := &accessSession{ctx: t.Context(), grant: s.grant}
	expired.grant.ExpiresAt = time.Now().Add(-time.Second)
	if expired.permit(command{Action: "read"}) {
		t.Fatal("expired grant")
	}
	delete(cfg.Accounts, "editor")
	if e := writeSettings(config, cfg); e != nil {
		t.Fatal(e)
	}
	req("/api", c, command{Action: "state"}, 401)
	req("/identity", b, nil, 401)
}
