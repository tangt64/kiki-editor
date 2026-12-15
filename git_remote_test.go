package main

import (
	"encoding/pem"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise real smart HTTP against a disposable loopback Git server.
func TestGitLoopback(t *testing.T) {
	if os.Getenv("KIKI_GIT_INTEGRATION") != "1" {
		t.Skip("optional Git HTTPS integration")
	}
	if _, e := exec.LookPath("git"); e != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	t.Setenv("KIKI_CONFIG_HOME", filepath.Join(root, "prefs"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("NO_PROXY", "127.0.0.1")
	git := func(dir string, args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("%s %v", out, e)
		}
		return strings.TrimSpace(string(out))
	}
	path := filepath.Join(git(root, "--exec-path"), "git-http-backend")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if _, e := os.Stat(path); e != nil {
		t.Skip("git-http-backend unavailable")
	}
	backend := &cgi.Handler{Path: path, Dir: root, Env: []string{"GIT_PROJECT_ROOT=" + filepath.ToSlash(root), "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "demo" || pass != "fixture" {
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(401)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	defer server.Close()
	cert := filepath.Join(root, "server.pem")
	if e := os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("GIT_SSL_CAINFO", cert)
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_1", "credential.helper")
	t.Setenv("GIT_CONFIG_VALUE_1", "!f() { if test \"$1\" = get; then echo username=demo; echo password=fixture; fi; }; f")
	t.Setenv("GIT_CONFIG_KEY_0", "http.sslBackend")
	t.Setenv("GIT_CONFIG_VALUE_0", "openssl")
	git(root, "init", "-b", "main", "seed")
	seed := filepath.Join(root, "seed")
	commit := func(dir, body string) {
		if e := os.WriteFile(filepath.Join(dir, "example.txt"), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
		git(dir, "add", "example.txt")
		git(dir, "-c", "user.name=Demo", "-c", "user.email=demo@example.invalid", "commit", "-m", body)
	}
	commit(seed, "first")
	git(root, "clone", "--bare", "seed", "demo.git")
	remote := filepath.Join(root, "demo.git")
	git(remote, "config", "http.receivepack", "true")
	url := server.URL + "/demo.git"
	work := filepath.Join(root, "checkout")
	p := devProject(t)
	defer p.closeLinks()
	if _, e := p.repository(t.Context(), command{Choice: "clone", Confirmed: true, Text: url, Path: work}); e != nil {
		t.Fatal("clone", e)
	}
	q, e := newProject(work, false)
	if e != nil {
		t.Fatal(e)
	}
	defer q.root.Close()
	q.Tools.Enabled = true
	run := func(action string) {
		v, e := q.repoInfo(t.Context())
		if e != nil {
			t.Fatal(e)
		}
		if _, e = q.repository(t.Context(), command{Choice: action, Text: url, Confirmed: true, Version: q.Version, Lang: v.Revision}); e != nil {
			t.Fatal(action, e)
		}
	}
	commit(seed, "second")
	git(seed, "push", remote, "main")
	run("fetch")
	if git(work, "show", "HEAD:example.txt") != "first" {
		t.Fatal("fetch changed files")
	}
	run("pull")
	if git(work, "show", "HEAD:example.txt") != "second" {
		t.Fatal("pull")
	}
	commit(work, "third")
	if git(remote, "show", "HEAD:example.txt") != "second" {
		t.Fatal("early push")
	}
	run("push")
	if git(remote, "show", "HEAD:example.txt") != "third" {
		t.Fatal("push")
	}
}
