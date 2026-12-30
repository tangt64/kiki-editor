package main

import (
	"context"
	"io"
	"kiki-editor/internal/lab"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCodeHistorySharedPermissions(t *testing.T) {
	perms := map[lab.Action]bool{lab.Read: true, lab.Propose: true}
	s := accessSession{project: fixture(t), ctx: context.Background(), grant: lab.Grant{
		Scope:       lab.Scope{Provider: "shared", User: "user", Project: "demo", Workspace: "w", Resource: "r"},
		Permissions: perms, ExpiresAt: time.Now().Add(time.Minute),
	}}
	list := command{Action: "codeHistory", Choice: "list"}
	ask := command{Action: "codeHistory", Choice: "ask"}
	if !s.permit(list) || s.permit(ask) {
		t.Fatal("model access must be separate from history access")
	}
	perms[lab.SendToModel] = true
	if !s.permit(ask) {
		t.Fatal("authorized question denied")
	}
	for _, action := range []lab.Action{lab.Read, lab.Propose} {
		delete(perms, action)
		if s.permit(list) || s.permit(ask) {
			t.Fatal("missing permission", action)
		}
		perms[action] = true
	}
}

func TestCodeHistoryApprovalAndRecovery(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	p := fixture(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "Return only the entire") {
			mockAnswer(w, "A\nb\nC\n")
			return
		}
		if strings.Contains(string(body), "OUT_OF_SCOPE") || strings.Contains(string(body), "other") {
			t.Error("unexpected model context")
		}
		mockAnswer(w, "설명")
	})
	t.Setenv("KIKI_STREAM", "0")
	if err := p.generate(t.Context(), command{Action: "ask", Text: "OUT_OF_SCOPE", Paths: []string{"a.go"}}, func(token) error { return nil }); err != nil {
		t.Fatal(err)
	}
	action := command{Action: "codeHistory", Path: "a.go", Version: p.Version, Choice: "enable", Confirmed: true}
	if _, err := p.codeHistory(t.Context(), action); err != nil {
		t.Fatal(err)
	}
	thread := p.codeThreads[1]
	action.Choice, action.Text, action.Lang = "ask", "설명해줘", "초급"
	action.ID, action.Thread, action.ThreadRevision = 1, thread.ID, thread.Revision
	if _, err := p.codeHistory(t.Context(), action); err != nil {
		t.Fatal(err)
	}
	if _, err := p.codeHistory(t.Context(), action); err == nil {
		t.Fatal("stale reply accepted")
	}
	if p.Version != action.Version || p.Final || p.Review[0].Blocks[1].Decision != "" {
		t.Fatal("question changed review")
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
	decide(t, p, 0, "exclude")
	decide(t, p, 1, "keep")
	do(t, p, "final")
	do(t, p, "approve")
	checkDisk(t, p, "a\nb\nC\n", "other\r\n")
	restored, err := newProject(p.root.Name(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.root.Close()
	load := func() []*codeThread {
		v, err := restored.codeHistory(t.Context(), command{Path: "a.go", Choice: "list", Text: "a\nb\nC\n"})
		if err != nil {
			t.Fatal(err)
		}
		return v.(codeHistoryView).Threads
	}
	got := load()
	if len(got) != 1 || !got[0].Matches || got[0].Line != 3 || got[0].ID != thread.ID || got[0].Turns[0].Answer != "설명" {
		t.Fatal("wrong restored block")
	}
	if err = os.WriteFile(filepath.Join(p.root.Name(), "a.go"), []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	if load()[0].Matches {
		t.Fatal("stale line reference")
	}
	action.Version, action.ThreadRevision = restored.Version, thread.Revision
	if _, err = restored.codeHistory(t.Context(), action); err != nil {
		t.Fatal(err)
	}
	action.Choice = "delete"
	if _, err = restored.codeHistory(t.Context(), action); err == nil {
		t.Fatal("stale delete")
	}
	action.ThreadRevision = load()[0].Revision
	if _, err = restored.codeHistory(t.Context(), action); err != nil || len(load()) != 0 {
		t.Fatal("deletion failed", err)
	}
}

func TestCodeHistoryRevisionAndOptIn(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	p := fixture(t)
	inputs := batch()[:1]
	p.start(inputs, exactProposals(inputs), "generate", "")
	p.beginCodeThreads()
	p.refreshReview()
	second := p.codeThreads[1]
	if err := p.act(command{Action: "revise", Path: "a.go", Text: "a\nb\nC\n", Choice: p.Candidate}); err != nil {
		t.Fatal(err)
	}
	if len(p.codeThreads) != 1 || p.codeThreads[0] != second {
		t.Fatal("thread remapped to a different block")
	}
	decide(t, p, 0, "keep")
	do(t, p, "final")
	do(t, p, "approve")
	_, book, err := p.readCodeArchive()
	if err != nil || book.Enabled || len(book.Threads) != 0 {
		t.Fatal("saved without opt-in")
	}
}
