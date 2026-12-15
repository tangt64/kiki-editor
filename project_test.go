package main

import (
	"context"
	"errors"

	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) *project {
	t.Helper()
	dir := t.TempDir()
	for path, value := range map[string]string{"a.go": "a\nb\nc\n", "sub/b.txt": "other\r\n", ".env": "hidden", "bin": "a\x00b"} {
		name := filepath.Join(dir, path)
		if e := os.MkdirAll(filepath.Dir(name), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(name, []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	p, e := newProject(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { p.root.Close() })
	return p
}

func checkDisk(t *testing.T, p *project, a, b string) {
	t.Helper()
	for name, value := range map[string]string{"a.go": a, "sub/b.txt": b} {
		if got, e := p.read(name); e != nil || got != value {
			t.Fatalf("%s = %q want %q err %v", name, got, value, e)
		}
	}
}

func do(t *testing.T, p *project, action string) {
	t.Helper()
	if e := p.act(command{Action: action, Version: p.Version}); e != nil {
		t.Fatalf("%s: %v", action, e)
	}
}

func decide(t *testing.T, p *project, id int, choice string) {
	t.Helper()
	if e := p.act(command{Action: "decide", ID: id, Choice: choice, Version: p.Version}); e != nil {
		t.Fatal(e)
	}
}

func batch() []change {
	return []change{{"a.go", "a\nb\nc\n", "A\nb\nC\n"}, {"sub/b.txt", "other\r\n", "new\n"}}
}

func TestMultiFileReview(t *testing.T) {
	p := fixture(t)
	if len(p.Files) != 2 {
		t.Fatal(p.Files)
	}
	for _, path := range []string{"../a.go", ".env", "bin", "missing"} {
		if _, e := p.read(path); e == nil {
			t.Fatal(path)
		}
	}
	if e := p.act(command{Action: "edit", Changes: batch()}); e != nil {
		t.Fatal(e)
	}
	for _, a := range []string{"approve", "final", "test", "edit", "ask", "restore"} {
		if p.allowedAction(command{Action: a, Version: p.Version}) == nil && p.act(command{Action: a, Version: p.Version}) == nil {
			t.Fatal(a)
		}
	}
	decide(t, p, 0, "keep")
	decide(t, p, 1, "exclude")
	if e := p.act(command{Action: "final", Version: p.Version}); e == nil {
		t.Fatal("missing decision")
	}
	decide(t, p, 2, "keep")
	do(t, p, "final")
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
	if e := p.act(command{Action: "approve", Version: p.Version - 1}); e == nil {
		t.Fatal("stale")
	}
	do(t, p, "approve")
	checkDisk(t, p, "A\nb\nc\n", "new\r\n")
	do(t, p, "restore")
	checkDisk(t, p, "A\nb\nc\n", "new\r\n")
	decide(t, p, 0, "keep")
	decide(t, p, 1, "keep")
	do(t, p, "final")
	do(t, p, "approve")
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
}

func TestRollbackAndConflict(t *testing.T) {
	p := fixture(t)
	n := 0
	err := replaceBatch(p.root, batch(), func(from, to string) error {
		n++
		if n == 2 {
			return errors.New("injected failure")
		}
		return renameFile(p.root, from, to)
	})
	if n != 2 || err == nil {
		t.Fatal(n, err)
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
	if e := p.act(command{Action: "edit", Changes: batch()}); e != nil {
		t.Fatal(e)
	}
	for i := range 3 {
		decide(t, p, i, "keep")
	}
	do(t, p, "final")
	if e := p.root.WriteFile("sub/b.txt", []byte("external"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := p.act(command{Action: "approve", Version: p.Version}); e == nil || !p.Final {
		t.Fatal(e)
	}
	checkDisk(t, p, "a\nb\nc\n", "external")
	do(t, p, "reject")
}

func TestDiffRoundTrip(t *testing.T) {
	for _, a := range []string{"", "a", "\n", "a\r\n", "a\nb\na", "한글\n\n"} {
		for _, b := range []string{"", "a", "\n", "b\n", "한글", "a\nb\nb", "a\r\n\r\n"} {
			p := proposal{"a", a, diff(a, b)}
			got, e := p.compose(false)
			if e != nil || got != b {
				t.Fatal(a, b, got, e)
			}
		}
	}
}

func mockStream(t *testing.T, handler http.HandlerFunc) {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("KIKI_MODEL", "mock")
	t.Setenv("KIKI_URL", server.URL)
	t.Setenv("KIKI_STREAM", "1")
}

const chunk = `data: {"choices":[{"delta":{"content":"first"}}]}` + "\n\n"
const done = `data: {"choices":[{"delta":{"content":"!"},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"

func TestStreamRetryRewrite(t *testing.T) {
	p := fixture(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s := string(body)
		if !strings.Contains(s, `"stream":true`) || strings.Contains(s, "other") {
			t.Error(s)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, chunk)
		if strings.Contains(s, "incomplete") {
			return
		}
		if strings.Contains(s, "Revision request: revise") {
			if !strings.Contains(s, "first!") {
				t.Error("missing previous")
			}
			io.WriteString(w, strings.Replace(done, "!", " revised", 1))
			return
		}
		io.WriteString(w, done)
	})
	var tokens string
	send := func(t token) error { tokens += t.Delta; return nil }
	ask := command{Action: "ask", Paths: []string{"a.go"}, Text: "incomplete"}
	if p.generate(t.Context(), ask, send) == nil || len(p.Review) != 0 || p.Busy {
		t.Fatal("truncated")
	}
	ask.Text = "rewrite"
	tokens = ""
	if err := p.generate(t.Context(), ask, send); err != nil || tokens != "first!" {
		t.Fatal(tokens, err)
	}
	decide(t, p, 0, "keep")
	rev := command{Action: "rewrite", Version: p.Version, Text: "revise"}
	if err := p.generate(t.Context(), rev, send); err != nil {
		t.Fatal(err)
	}
	if p.Review[0].Blocks[0].Decision != "" || p.act(command{Action: "approve", Version: rev.Version}) == nil {
		t.Fatal("stale approval")
	}
	decide(t, p, 0, "keep")
	do(t, p, "final")
	do(t, p, "approve")
	checkDisk(t, p, "first revised", "other\r\n")
}

func TestCancelAndBusy(t *testing.T) {
	p := fixture(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, chunk)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ask := command{Action: "ask", Paths: []string{"a.go"}, Text: "test"}
	received := false
	err := p.generate(ctx, ask, func(tok token) error {
		received = true
		if tok.Delta != "first" || !p.Busy {
			t.Fatal(tok)
		}
		if p.generate(ctx, ask, nil) == nil || p.act(command{Action: "approve"}) == nil {
			t.Fatal("busy")
		}
		cancel()
		return nil
	})
	if !received || err == nil || p.Version != 0 || p.Busy || len(p.Review) != 0 {
		t.Fatal(err)
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
}

func TestGitAndTestCommand(t *testing.T) {
	p := fixture(t)
	git := exec.Command("git", "init", "-b", "main")
	git.Dir = p.root.Name()
	if out, e := git.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	p.git()
	if p.Branch != "main" || p.Git["sub/b.txt"] != "??" {
		t.Fatal(p.Git, p.Branch)
	}
	c := command{Action: "test"}
	if _, e := p.test(t.Context(), c); e == nil {
		t.Fatal("unexpected execution")
	}
	p.Test = "go test ."
	for f, body := range map[string]string{"a.go": "package demo", "go.mod": "module demo\ngo 1.25\n", "a_test.go": `package demo
import ("testing";"os")
func TestExample(t *testing.T){if os.Getenv("KIKI_KEY")!=""{t.Fatal("secret")}}`} {
		if e := p.root.WriteFile(f, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("KIKI_KEY", "dummy")
	out, e := p.test(t.Context(), c)
	if e != nil || !strings.HasSuffix(out, "PASS") {
		t.Fatal(out, e)
	}
}

func TestLocalAPI(t *testing.T) {
	p := fixture(t)
	h := handler(p, "local", "token")
	for _, tc := range []struct {
		host, key string
		want      int
	}{{"remote", "token", 403}, {"local", "", 403}, {"local", "token", 200}} {
		req := httptest.NewRequest("POST", "http://"+tc.host+"/api", strings.NewReader(`{"Action":"read","Path":"a.go"}`))
		req.Header.Set("X-Kiki", tc.key)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatal(tc, rec.Code)
		}
	}

}

func TestLargeDiff(t *testing.T) {
	middle := strings.Repeat("unchanged\n", 6000)
	a, b := "before\n"+middle+"end\n", "after\n"+middle+"finish\n"
	p := proposal{"x", a, diff(a, b)}
	if got, e := p.compose(false); e != nil || got != b || len(p.Blocks) != 2 {
		t.Fatal(len(p.Blocks), e)
	}
}

func TestPlanRequiresSuccessfulSave(t *testing.T) {
	p := fixture(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(string(body), "second step") {
			if !strings.Contains(string(body), "first!") {
				t.Error("next did not see saved text")
			}
			io.WriteString(w, strings.Replace(chunk, "first", "second", 1))
		} else {
			io.WriteString(w, chunk)
		}
		io.WriteString(w, done)
	})
	send := func(token) error { return nil }
	start := command{Action: "ask", Text: "first step", Plan: []string{"second step"}, Paths: []string{"a.go"}}
	next := func() error { return p.generate(t.Context(), command{Action: "next", Version: p.Version}, send) }
	if e := p.generate(t.Context(), start, send); e != nil {
		t.Fatal(e)
	}
	if next() == nil {
		t.Fatal("advanced before approval")
	}
	decide(t, p, 0, "keep")
	do(t, p, "final")
	if next() == nil {
		t.Fatal("advanced after final preview")
	}
	if e := p.root.WriteFile("a.go", []byte("external"), 0600); e != nil {
		t.Fatal(e)
	}
	if p.act(command{Action: "approve", Version: p.Version}) == nil || next() == nil || p.Step != 0 {
		t.Fatal("advanced after conflict")
	}
	if e := p.root.WriteFile("a.go", []byte("a\nb\nc\n"), 0600); e != nil {
		t.Fatal(e)
	}
	do(t, p, "approve")
	if p.Step != 1 || p.allowedAction(command{Action: "ask", Version: p.Version}) == nil {
		t.Fatal("step gate")
	}
	if e := next(); e != nil {
		t.Fatal(e)
	}
	do(t, p, "reject")
	if next() == nil || p.Step != 0 || len(p.Plan) != 0 {
		t.Fatal("reject advanced")
	}
	checkDisk(t, p, "first!", "other\r\n")
}

func TestTwoSelectedFilesStream(t *testing.T) {
	p := fixture(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "other") || !strings.Contains(string(body), "a.go") || strings.Contains(string(body), "hidden") {
			t.Error("wrong context")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, chunk+done)
	})
	paths := []string{"a.go", "sub/b.txt"}
	byFile := map[string]string{}
	e := p.generate(t.Context(), command{Action: "ask", Paths: paths, Text: "rewrite"}, func(tok token) error { byFile[tok.Path] += tok.Delta; return nil })
	if e != nil || len(p.Review) != 2 || byFile[paths[0]] != "first!" || byFile[paths[1]] != "first!" {
		t.Fatal(e, byFile)
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
}

func TestConsoleAndWebSameFile(t *testing.T) {
	p := fixture(t)
	cli := session{path: filepath.Join(p.root.Name(), "a.go"), Base: "a\nb\nc\n"}
	edit := func(next string) {
		t.Helper()
		if e := cli.act(request{"edit", next, cli.Version}); e != nil {
			t.Fatal(e)
		}
		if e := p.act(command{Action: "edit", Version: p.Version, Changes: []change{{"a.go", cli.Base, next}}}); e != nil {
			t.Fatal(e)
		}
	}
	cliAction := func(action string) error { return cli.act(request{action, "", cli.Version}) }
	edit("discard")
	do(t, p, "reject")
	if e := cliAction("reject"); e != nil {
		t.Fatal(e)
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
	edit("console wins")
	decide(t, p, 0, "keep")
	do(t, p, "final")
	if e := cliAction("approve"); e != nil {
		t.Fatal(e)
	}
	if e := p.act(command{Action: "approve", Version: p.Version}); e == nil {
		t.Fatal("web missed conflict")
	}
	do(t, p, "reject")
	checkDisk(t, p, "console wins", "other\r\n")
	edit("web wins")
	decide(t, p, 0, "keep")
	do(t, p, "final")
	do(t, p, "approve")
	if cliAction("approve") == nil {
		t.Fatal("console missed conflict")
	}
	checkDisk(t, p, "web wins", "other\r\n")
}
