package main

import (
	"context"
	"kiki-editor/internal/lab"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoragePermissionsAndCreation(t *testing.T) {
	root := t.TempDir()
	private := t.TempDir()
	t.Setenv("KIKI_CONFIG_HOME", private)
	p, e := newProject(root, false)
	if e != nil {
		t.Fatal(e)
	}
	defer p.root.Close()
	p.Beta = true
	p.private = private
	p.StorageLimit = quotaBytes()
	auth := &accessSession{project: p, ctx: context.Background(), grant: lab.Grant{Scope: lab.Scope{Provider: "shared", User: "user", Project: "demo", Workspace: "w", Resource: "r"}, Permissions: map[lab.Action]bool{lab.Read: true, lab.Propose: true}, ExpiresAt: time.Now().Add(time.Hour)}}
	p.access = auth
	call := func(kind, path, text, ticket string, confirmed bool) (any, error) {
		return p.manageFiles(command{Action: "storage", Choice: kind, Version: p.Version, Path: path, Text: text, Lang: ticket, Confirmed: confirmed})
	}
	if _, e = call("list", ".", "", "", false); e != nil {
		t.Fatal(e)
	}
	if _, e = call("mkdir", "private", "", "", true); e == nil {
		t.Fatal("approve permission required")
	}
	auth.grant.Permissions[lab.Approve] = true
	for _, path := range []string{"../x", "a/../b", "/abs", "C:/a", "\\server", "hidden/.env", ".git/config", ".git", "folder/", "node_modules/test", "dist", "a:b"} {
		if _, e = call("upload", path, "sample", "", false); e == nil {
			t.Fatal(path)
		}
	}
	for _, text := range []string{"a\x00b", strings.Repeat("a", 131073)} {
		if _, e = call("upload", "x", text, "", false); e == nil {
			t.Fatal("unexpected text")
		}
	}
	if _, e = call("mkdir", "한글", "", "", true); e != nil {
		t.Fatal(e)
	}
	cancelled, e := call("blank", "cancelled.txt", "", "", false)
	if e != nil {
		t.Fatal(e)
	}
	old := cancelled.(fileIntake).Ticket
	if _, e = call("cancel", "", "", old, false); e != nil {
		t.Fatal(e)
	}
	if _, e = call("create", "", "", old, true); e == nil {
		t.Fatal("cancelled draft")
	}
	entry, e := call("upload", "한글/demo.txt", "keep", "", false)
	if e != nil {
		t.Fatal(e)
	}
	ticket := entry.(fileIntake).Ticket
	if _, e = call("create", "", "", ticket, false); e == nil {
		t.Fatal("missing confirmation")
	}
	if _, e = call("create", "other", "changed", ticket, true); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(root, "한글", "demo.txt"))
	if e != nil || string(b) != "keep" {
		t.Fatal("approval content changed")
	}
	if _, e = call("create", "", "", ticket, true); e == nil {
		t.Fatal("replay")
	}
	if _, e = call("rmdir", "한글", "", "", true); e == nil {
		t.Fatal("non-empty folder")
	}
	entry, e = call("blank", "race.txt", "", "", false)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(root, "race.txt"), []byte("external"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = call("create", "", "", entry.(fileIntake).Ticket, true); e == nil {
		t.Fatal("external overwrite")
	}
	if data, _ := os.ReadFile(filepath.Join(root, "race.txt")); string(data) != "external" {
		t.Fatal("race")
	}
	p.Review = []proposal{{}}
	if _, e = call("mkdir", "blocked", "", "", true); e == nil {
		t.Fatal("pending")
	}
	p.Review = nil
	if _, e = p.manageFiles(command{Action: "storage", Choice: "mkdir", Path: "old", Confirmed: true, Version: p.Version - 1}); e == nil {
		t.Fatal("stale")
	}
	t.Setenv("KIKI_BETA_STORAGE_MIB", "1")
	if e = os.WriteFile(filepath.Join(private, "full"), make([]byte, 1<<20), 0600); e != nil {
		t.Fatal(e)
	}
	entry, e = call("project", "demo", "", "", false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = call("create", "", "", entry.(fileIntake).Ticket, true); e == nil {
		t.Fatal("quota")
	}
	if _, e = os.Stat(filepath.Join(root, "demo")); !os.IsNotExist(e) {
		t.Fatal("project created over quota")
	}
}
func TestStorageRejectLinks(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	if err := os.Symlink(other, filepath.Join(root, "linked")); err != nil {
		t.Skip("no symlink permission")
	}
	p, e := newProject(root, false)
	if e != nil {
		t.Fatal(e)
	}
	defer p.root.Close()
	if _, e = p.manageFiles(command{Action: "storage", Choice: "mkdir", Path: "linked/test", Confirmed: true}); e == nil {
		t.Fatal("linked folder")
	}
}
