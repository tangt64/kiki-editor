package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHistoryClientsAndStaleReplies(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("KIKI_STREAM", "0")
	web := fixture(t)
	old := seedHistory(t, web)
	path, a, err := web.readCodeArchive()
	if err != nil {
		t.Fatal(err)
	}
	// An unversioned beta.4 file must load without a destructive migration.
	raw, _ := json.Marshal(map[string]any{"Enabled": true, "Threads": a.Threads})
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	gui, err := newProject(web.root.Name(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer gui.root.Close()
	gui.client = "GUI"
	call := command{Choice: "ask", Path: old.Path, Thread: old.ID, ThreadRevision: old.Revision, Text: "더 설명해줘", Confirmed: true, Lang: "고급"}
	mockStream(t, func(w http.ResponseWriter, r *http.Request) { mockAnswer(w, "설명") })
	v, err := gui.codeHistory(t.Context(), call)
	if err != nil {
		t.Fatal(err)
	}
	if v.(codeThread).Turns[1].Client != "GUI" {
		t.Fatal("missing client")
	}
	if _, err := web.codeHistory(t.Context(), call); err == nil {
		t.Fatal("stale conversation accepted")
	}
	// A locked transaction must wait for a concurrent writer, not overwrite it.
	lock, err := gui.lockHistory()
	if err != nil {
		t.Fatal(err)
	}
	loaded := make(chan error, 1)
	go func() {
		v, e := web.codeHistory(t.Context(), command{Choice: "list", Path: old.Path})
		if e == nil && (v.(codeHistoryView).Level != "고급" || len(v.(codeHistoryView).Threads[0].Turns) != 2) {
			e = staleThread
		}
		loaded <- e
	}()
	select {
	case <-loaded:
		lock.Close()
		t.Fatal("reader raced lock")
	case <-time.After(100 * time.Millisecond):
	}
	lock.Close()
	if err = <-loaded; err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(path)
	if err != nil || !bytes.Contains(raw, []byte("Schema")) {
		t.Fatal("schema migration", err)
	}
	if err = os.WriteFile(path, []byte("{\"Schema\":999}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = gui.codeHistory(t.Context(), command{Choice: "enable", Confirmed: true, Path: old.Path}); err == nil {
		t.Fatal("overwrote future version")
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "999") {
		t.Fatal("damaged unknown format")
	}
}
