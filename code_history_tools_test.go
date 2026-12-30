package main

import (
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func seedHistory(t *testing.T, p *project) *codeThread {
	t.Helper()
	now := time.Now().UTC().Add(-time.Minute)
	record := &codeThread{
		ID: rand.Text(), Revision: rand.Text(), Path: "a.go", Line: 2, FileHash: historyHash("a\nb\nc\n"),
		Prompt: "요청", Before: "old\n", After: "b\n", Head: strings.Repeat("a", 40), SavedAt: now,
		Turns: []codeTurn{{Question: "질문", Answer: "Example answer", Level: "초급", At: now}},
	}
	path, _, err := p.readCodeArchive()
	if err != nil {
		t.Fatal(err)
	}
	if err = p.writeCodeArchive(path, codeArchive{Enabled: true, Threads: []*codeThread{record}}); err != nil {
		t.Fatal(err)
	}
	return record
}

func TestHistoryRelocationSearchAndRename(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	p := fixture(t)
	record := seedHistory(t, p)
	for text, want := range map[string]int{"a\nb\nc\n": 2, "x\na\nb\nc\n": 3, "b\nb\n": 0, "abc\n": 0, "b": 1, "b\nabc\nb\n": 0} {
		if got := locateHistory(record, text, historyHash(text)); got != want {
			t.Fatalf("match %q = %d", text, got)
		}
	}
	c := command{Choice: "search", Path: "sub/b.txt", Text: "EXAMPLE"}
	value, err := p.codeHistory(t.Context(), c)
	if err != nil || len(value.([]*codeThread)) != 1 {
		t.Fatal("cross-file search", err)
	}
	delete(p.allowed, "a.go")
	value, err = p.codeHistory(t.Context(), c)
	if err != nil || len(value.([]*codeThread)) != 0 {
		t.Fatal("inaccessible path in results", err)
	}
	if err = os.Rename(filepath.Join(p.root.Name(), "a.go"), filepath.Join(p.root.Name(), "moved.go")); err != nil {
		t.Fatal(err)
	}
	p.allowed["moved.go"] = true
	c = command{Choice: "list", Path: "moved.go", Text: "a\nb\nc\n"}
	value, err = p.codeHistory(t.Context(), c)
	if err != nil || len(value.(codeHistoryView).Candidates) != 1 || len(value.(codeHistoryView).Threads) != 0 {
		t.Fatal("rename should require confirmation", err)
	}
	c.Choice, c.Thread, c.ThreadRevision = "relink", record.ID, record.Revision
	if _, err = p.codeHistory(t.Context(), c); err == nil {
		t.Fatal("unconfirmed relink")
	}
	c.Confirmed = true
	if _, err = p.codeHistory(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	if _, err = p.codeHistory(t.Context(), c); err == nil {
		t.Fatal("stale relink")
	}
	c.Choice = "markers"
	value, err = p.codeHistory(t.Context(), c)
	if err != nil || len(value.([]codeMarker)) != 1 || value.([]codeMarker)[0].Line != 2 {
		t.Fatal("missing marker", err)
	}
}

func TestHistoryBackupSafetyAndRetention(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	p := fixture(t)
	record := seedHistory(t, p)
	c := command{Choice: "export", Path: "a.go", Confirmed: true}
	data, err := p.codeHistory(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	backup := data.(codeBackup)
	c.Choice, c.Backup = "import", &backup
	if count, err := p.codeHistory(t.Context(), c); err != nil || count != 0 {
		t.Fatal("duplicate overwrite", err)
	}
	different := *record
	different.ID = rand.Text()
	different.SavedAt = time.Now().UTC().AddDate(0, 0, -9)
	different.After = "example\r\n"
	bad := *record
	bad.Path = "../bad"
	backup.Threads = []*codeThread{&different, &bad}
	if _, err = p.codeHistory(t.Context(), c); !errors.Is(err, invalidBackup) {
		t.Fatal("invalid path", err)
	}
	bad.Path = "a.go"
	bad.Before = "api_key = example"
	if _, err = p.codeHistory(t.Context(), c); !errors.Is(err, sensitiveHistory) {
		t.Fatal("sensitive backup", err)
	}
	backup.Threads = backup.Threads[:1]
	if count, err := p.codeHistory(t.Context(), c); err != nil || count != 1 {
		t.Fatal("partial import", err)
	}
	_, a, err := p.readCodeArchive()
	if err != nil || len(a.Threads) != 2 || !a.Threads[0].Imported || a.Threads[1].Revision != record.Revision {
		t.Fatal("restored record", err)
	}
	c.Choice, c.Days = "retention", 7
	if _, err = p.codeHistory(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	_, a, err = p.readCodeArchive()
	if err != nil || len(a.Threads) != 1 || a.Threads[0].ID != record.ID || a.Days != 7 {
		t.Fatal("retention", err)
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
}

func TestHistoryConversationRequiresApproval(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("KIKI_STREAM", "0")
	p := fixture(t)
	record := seedHistory(t, p)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "Example answer") || strings.Contains(string(body), "other") {
			t.Error("wrong context")
		}
		mockAnswer(w, "a\nrevised\nc\n")
	})
	c := command{Action: "ask", Choice: "conversation", Text: "fix", Path: "a.go", Paths: []string{"a.go"}, Bases: map[string]string{"a.go": "a\nb\nc\n"}, Thread: record.ID, ThreadRevision: record.Revision}
	generate := func(c command) error { return p.generate(t.Context(), c, func(token) error { return nil }) }
	if generate(c) == nil {
		t.Fatal("unconfirmed generation")
	}
	c.Confirmed = true
	stale := c
	stale.ThreadRevision = rand.Text()
	if generate(stale) == nil {
		t.Fatal("stale revision")
	}
	other := c
	other.Paths = []string{"a.go", "sub/b.txt"}
	if generate(other) == nil {
		t.Fatal("unexpected extra target")
	}
	if err := generate(c); err != nil {
		t.Fatal(err)
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
	if len(p.Review) != 1 || p.Final || len(p.codeThreads[0].Events) != 1 || len(p.codeThreads[0].Turns) > 0 {
		t.Fatal("expected fresh review and timeline")
	}
	c.Version = p.Version
	if generate(c) == nil {
		t.Fatal("second request during review")
	}
	do(t, p, "reject")
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
}

func TestHistoryPendingConversationWindow(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("KIKI_STREAM", "0")
	p := fixture(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		text := string(b)
		if strings.Contains(text, "omitted-turn") || !strings.Contains(text, "second-turn") || !strings.Contains(text, "fourth-turn") || !strings.Contains(text, "Previous candidate") {
			t.Error("wrong pending rewrite window")
		}
		mockAnswer(w, "a\nupdated\nc\n")
	})
	in := batch()[:1]
	p.start(in, exactProposals(in), "first", "")
	p.beginCodeThreads()
	p.refreshReview()
	for _, th := range p.codeThreads {
		th.addEvent("코드 생성", time.Now().UTC())
	}
	thread := p.codeThreads[0]
	for _, text := range []string{"omitted-turn", "second-turn", "third-turn", "fourth-turn"} {
		thread.Turns = append(thread.Turns, codeTurn{Question: text, Answer: "reply"})
	}
	c := command{Action: "rewrite", Choice: "conversation", Path: "a.go", Confirmed: true, ID: thread.Block, Thread: thread.ID, ThreadRevision: thread.Revision, Text: "revise", Version: p.Version}
	if err := p.generate(t.Context(), c, func(token) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if p.Final || p.codeThreads[0].ID == thread.ID || len(p.codeThreads[0].Events) != 2 || len(p.codeThreads[0].Turns) != 0 || p.Review[0].Blocks[0].Decision != "" {
		t.Fatal("old approvals or conversation reused")
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
}
