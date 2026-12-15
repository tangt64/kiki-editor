package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJournalLifecycle(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("KIKI_RESOURCE_ID", "")
	p := devProject(t)
	change1 := change{"main.go", code, code + "// proposal\n"}
	if e := p.act(command{Action: "edit", Changes: []change{change1}}); e != nil {
		t.Fatal(e)
	}
	p.Audit = &assessment{Requirements: []string{"works"}, Checks: []Finding{{Status: "pass", Evidence: "previous"}}}
	p.Verification = "previous run"
	if _, e := p.journalAction(command{Choice: "save", Version: p.Version, ID: 7, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	if e := p.act(command{Action: "decide", ID: 0, Choice: "keep", Version: p.Version}); e != nil {
		t.Fatal(e)
	}
	q, e := newProject(p.root.Name(), false)
	if e != nil {
		t.Fatal(e)
	}
	defer q.root.Close()
	j, e := q.readJournal()
	if e != nil || j.Audit == nil || len(j.History) == 0 {
		t.Fatal(j, e)
	}
	t.Setenv("KIKI_RESOURCE_ID", "different")
	if other, e := q.readJournal(); e != nil || other.Digest != "" {
		t.Fatal("scope leaked")
	}
	t.Setenv("KIKI_RESOURCE_ID", "")
	resume := command{Choice: "resume", Text: j.Digest, Confirmed: true}
	if e := q.root.WriteFile("main.go", []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := q.journalAction(resume); e == nil {
		t.Fatal("conflict missed")
	}
	if e := q.root.WriteFile("main.go", []byte(code), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := q.journalAction(resume); e != nil {
		t.Fatal(e)
	}
	if q.Final || q.Audit != nil || q.Verification != "" || q.Review[0].Blocks[0].Decision != "" || q.allowedAction(command{Version: q.Version, Action: "ask"}) == nil {
		t.Fatal("decision reused")
	}
	if got, _ := q.read("main.go"); got != code {
		t.Fatal("early write")
	}
	for _, c := range []command{{Action: "decide", Choice: "keep"}, {Action: "final"}, {Action: "approve"}} {
		c.Version = q.Version
		if e := q.act(c); e != nil {
			t.Fatal(e)
		}
	}
	if got, _ := q.read("main.go"); got != change1.Text {
		t.Fatal("save")
	}
	if j, e = q.readJournal(); e != nil || len(j.Changes) != 0 || j.Outcome != "approve" {
		t.Fatal("not closed", e)
	}
	j.Expires = time.Now().Add(-time.Minute)
	if e = q.writeJournal(j); e != nil {
		t.Fatal(e)
	}
	if v, e := q.readJournal(); e != nil || v.Digest != "" {
		t.Fatal("expiry", e)
	}
}
func TestRepositoryWorkflow(t *testing.T) {
	if _, e := exec.LookPath("git"); e != nil {
		t.Skip("git unavailable")
	}
	for _, url := range []string{"https://token@host/a", "https://host/a?secret", "-u", "git@-option:x", "file:///tmp/x", "ssh://git@x/../a"} {
		if validAddress(url) {
			t.Fatal(url)
		}
	}
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	p := devProject(t)
	ctx := t.Context()
	for _, a := range [][]string{{"init", "-b", "main"}, {"config", "user.name", "Tester"}, {"config", "user.email", "test@example.invalid"}} {
		if _, e := gitRun(ctx, p.root.Name(), a...); e != nil {
			t.Fatal(a, e)
		}
	}
	info := func() repoView {
		v, e := p.repoInfo(ctx)
		if e != nil || !v.Root {
			t.Fatal(v, e)
		}
		return v
	}
	op := func(choice, text string) {
		r := info()
		c := command{Choice: choice, Path: "main.go", Text: text, Version: p.Version, Lang: r.Revision}
		if _, e := p.repository(ctx, c); e == nil {
			t.Fatal("missing confirmation")
		}
		c.Confirmed = true
		if _, e := p.repository(ctx, c); e != nil {
			t.Fatal(choice, e)
		}
		if _, e := p.repository(ctx, c); e == nil {
			t.Fatal("replay")
		}
	}
	op("origin", "https://example.invalid/demo.git")
	if info().Origin == "" {
		t.Fatal("origin")
	}
	op("stage", "")
	op("unstage", "")
	op("stage", "")
	op("commit", "first")
	r := info()
	if len(r.Commits) != 1 || !strings.Contains(r.Commits[0], "first") || r.Staged {
		t.Fatal(r)
	}
	if e := p.act(command{Version: p.Version, Action: "edit", Changes: []change{{"main.go", code, code + "// pending\n"}}}); e != nil {
		t.Fatal(e)
	}
	if _, e := p.repository(ctx, command{Choice: "stage", Path: "test.js", Version: p.Version, Confirmed: true, Lang: r.Revision}); e == nil {
		t.Fatal("pending")
	}
	if _, e := os.Stat(filepath.Join(p.root.Name(), ".git")); e != nil {
		t.Fatal(e)
	}
}
