package main

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func pendingFixture(t *testing.T) (*project, func() *project) {
	t.Helper()
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	p := fixture(t)
	in := batch()[:1]
	p.start(in, exactProposals(in), "first", "")
	p.beginCodeThreads()
	p.refreshReview()
	return p, func() *project {
		q, e := newProject(p.root.Name(), false)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { q.root.Close() })
		return q
	}
}
func storeDraft(t *testing.T, p *project) journal {
	t.Helper()
	_, e := p.journalAction(command{Choice: "save", Version: p.Version, ID: 7, IncludeQA: true, Confirmed: true})
	if e != nil {
		t.Fatal(e)
	}
	j, e := p.readSlot(0)
	if e != nil {
		t.Fatal(e)
	}
	return j
}
func restoreDraft(p *project, j journal) error {
	_, e := p.journalAction(command{Choice: "resume", Version: p.Version, Text: j.Digest, Confirmed: true})
	return e
}
func TestPendingRoundTrip(t *testing.T) {
	p, fresh := pendingFixture(t)
	t.Setenv("KIKI_STREAM", "0")
	mockStream(t, func(w http.ResponseWriter, r *http.Request) { mockAnswer(w, "첫 답변") })
	p.Audit = &assessment{Checks: []Finding{{Status: "pass"}}}
	p.Execution = &executionProof{Candidate: p.Candidate}
	initial := storeDraft(t, p)
	th := p.codeThreads[0]
	_, e := p.codeHistory(t.Context(), command{Choice: "ask", Path: th.Path, Confirmed: true, Text: "설명해 줘", Lang: "초급", Thread: th.ID, ThreadRevision: th.Revision})
	if e != nil {
		t.Fatal(e)
	}
	q := fresh()
	if restoreDraft(q, initial) == nil {
		t.Fatal("stale digest")
	}
	j, e := p.readJournal()
	if e != nil {
		t.Fatal(e)
	}
	if e = restoreDraft(q, j); e != nil {
		t.Fatal(e)
	}
	if !q.Resumed || q.Final || q.Execution != nil || q.Audit != nil || q.codeThreads[0].Turns[0].Answer != "첫 답변" || q.Candidate != p.Candidate {
		t.Fatal("resume lost context or trusted old evidence")
	}
	decide(t, q, 0, "keep")
	if p.act(command{Action: "decide", Choice: "keep"}) == nil {
		t.Fatal("stale review updated")
	}
	decide(t, q, 1, "keep")
	do(t, q, "final")
	checkDisk(t, q, "a\nb\nc\n", "other\r\n")
	do(t, q, "approve")
	if _, e = os.Stat(mustJournalPath(t, q)); !os.IsNotExist(e) {
		t.Fatal("draft retained")
	}
	if restoreDraft(fresh(), j) == nil {
		t.Fatal("replayed approval")
	}
}
func mustJournalPath(t *testing.T, p *project) string {
	t.Helper()
	path, e := p.journalPath(0)
	if e != nil {
		t.Fatal(e)
	}
	return path
}
func TestPendingNoConsentAndStaleApproval(t *testing.T) {
	p, fresh := pendingFixture(t)
	p.codeThreads[0].Turns = []codeTurn{{Question: "why?", Answer: "private response"}}
	if _, err := p.journalAction(command{Choice: "save", Confirmed: true, ID: 1, Slot: 1}); err != nil {
		t.Fatal(err)
	}
	if j, err := p.readSlot(1); err != nil || j.Draft != nil {
		t.Fatal("opt-out lost", err)
	}
	j := storeDraft(t, p)
	q := fresh()
	if err := restoreDraft(q, j); err != nil {
		t.Fatal(err)
	}
	decide(t, q, 0, "keep")
	decide(t, q, 1, "keep")
	do(t, q, "final")
	newer, err := q.readJournal()
	if err != nil {
		t.Fatal(err)
	}
	other := fresh()
	if err = restoreDraft(other, newer); err != nil {
		t.Fatal(err)
	}
	do(t, other, "reject")
	if err = q.act(command{Action: "approve", Version: q.Version}); err == nil {
		t.Fatal("stale approval accepted")
	}
	checkDisk(t, q, "a\nb\nc\n", "other\r\n")
}
func TestPendingDiscardConflictAndPrivacy(t *testing.T) {
	p, fresh := pendingFixture(t)
	p.codeThreads[0].Turns = []codeTurn{{Question: "why", Answer: "secret=redacted"}}
	if _, e := p.journalAction(command{Choice: "save", Confirmed: true, IncludeQA: true, ID: 7}); e == nil {
		t.Fatal("sensitive data")
	}
	p.codeThreads[0].Turns[0].Answer = "example"
	j := storeDraft(t, p)
	path := mustJournalPath(t, p)
	q := fresh()
	if e := q.root.WriteFile("a.go", []byte("new disk"), 0600); e != nil {
		t.Fatal(e)
	}
	if restoreDraft(q, j) == nil {
		t.Fatal("overwrote external change")
	}
	v, e := q.journalAction(command{Choice: "compare", Text: j.Digest, Confirmed: true})
	if e != nil || v.([]proposal)[0].Base != "new disk" {
		t.Fatal("comparison not current", e)
	}
	do(t, p, "reject")
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("discard retained draft")
	}
	if b, _ := q.read("a.go"); !strings.Contains(b, "new disk") {
		t.Fatal("disk changed")
	}
}

func TestPendingRejectMismatchedThreadAndExpiry(t *testing.T) {
	p, fresh := pendingFixture(t)
	j := storeDraft(t, p)
	other := fresh()
	original := j.Draft.Threads[0].After
	j.Draft.Threads[0].After = "unrelated code"
	if err := p.writeJournal(j); err != nil {
		t.Fatal(err)
	}
	j.Digest = j.digest()
	if err := restoreDraft(other, j); err == nil || len(other.Review) != 0 {
		t.Fatal("accepted a thread for a different block")
	}
	j.Draft.Threads[0].After = original
	j.Expires = time.Now().Add(-time.Minute)
	if err := p.writeJournal(j); err != nil {
		t.Fatal(err)
	}
	j.Digest = j.digest()
	if err := restoreDraft(other, j); err == nil || len(other.Review) != 0 {
		t.Fatal("accepted an expired draft")
	}
	if _, err := os.Stat(mustJournalPath(t, p)); !os.IsNotExist(err) {
		t.Fatal("expired draft not removed on access")
	}
	if err := p.act(command{Action: "decide", Version: p.Version, Choice: "keep"}); err == nil {
		t.Fatal("a stale action recreated an expired draft")
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
}

func TestReviewRollbackAndDamagedBackup(t *testing.T) {
	p, fresh := pendingFixture(t)
	if _, err := p.journalAction(command{Choice: "save", Confirmed: true, Version: p.Version, ID: 30}); err != nil {
		t.Fatal(err)
	}
	path := mustJournalPath(t, p)
	legacy, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"Draft":`, `"From":`, `"Turns":`} {
		if bytes.Contains(legacy, []byte(key)) {
			t.Fatalf("legacy format changed: %s", key)
		}
	}
	old, err := p.readJournal()
	if err != nil {
		t.Fatal(err)
	}
	p.codeThreads[0].Turns = []codeTurn{{Question: "why?", Answer: "kept"}}
	if _, err = p.journalAction(command{Choice: "save", Version: p.Version, ID: 7, Text: old.Digest, IncludeQA: true, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, backup[:len(backup)/2], 0600); err != nil {
		t.Fatal(err)
	}
	q := fresh()
	if _, err = q.readJournal(); err == nil {
		t.Fatal("corrupt backup accepted")
	}
	if _, err = q.journalAction(command{Choice: "save", Version: q.Version, ID: 7, Confirmed: true}); err == nil {
		t.Fatal("corrupted slot overwritten")
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, backup[:len(backup)/2]) {
		t.Fatal("damaged file lost")
	}
	if err = os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	if err = restoreDraft(q, old); err != nil || q.PendingQA {
		t.Fatal("legacy checkpoint", err)
	}
	if err = os.WriteFile(path, backup, 0600); err != nil {
		t.Fatal(err)
	}
	if err = q.act(command{Action: "decide", Version: q.Version, Choice: "keep"}); err == nil {
		t.Fatal("stale legacy session")
	}
	r := fresh()
	j, err := r.readJournal()
	if err != nil {
		t.Fatal(err)
	}
	if err = restoreDraft(r, j); err != nil || !r.PendingQA || r.codeThreads[0].Turns[0].Answer != "kept" {
		t.Fatal("recovered backup", err)
	}
	checkDisk(t, r, "a\nb\nc\n", "other\r\n")
}
