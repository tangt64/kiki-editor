package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStudioShelf(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "demo")
	if e := starter(root); e != nil {
		t.Fatal(e)
	}
	if e := starter(root); e == nil {
		t.Fatal("existing workspace replaced")
	}
	p, e := newProject(root, false)
	if e != nil {
		t.Fatal(e)
	}
	defer p.root.Close()
	c := command{Action: "designSave", Path: "실험", Text: `{"schema":1,"mode":"layout","layout":{"items":[]}}`}
	var first string
	for i := 0; i < 12; i++ {
		result, e := p.designs(c)
		if e != nil {
			t.Fatal(e)
		}
		entries := result.([]designEntry)
		if len(entries) != i+1 || entries[0].Text != "" {
			t.Fatal("list")
		}
		if i == 0 {
			first = entries[0].ID
		}
	}
	if _, e = p.designs(c); e == nil {
		t.Fatal("quota")
	}
	result, e := p.designs(command{Action: "designOpen", Choice: first})
	if e != nil || result.(designEntry).Text != c.Text {
		t.Fatal("old version")
	}
	del := command{Action: "designDelete", Choice: first}
	if _, e = p.designs(del); e == nil {
		t.Fatal("confirmation")
	}
	del.Confirmed = true
	if _, e = p.designs(del); e != nil {
		t.Fatal(e)
	}
	if _, e = p.designs(del); e == nil {
		t.Fatal("stale delete")
	}
	p.ReadOnly = true
	if _, e = p.designs(c); e == nil {
		t.Fatal("read only")
	}
}
func TestBetaExpiry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beta.accounts.json")
	admin := func(action string) {
		t.Helper()
		if e := betaAdmin(path, action, "testuser", 1, strings.NewReader("temporary-test-password"), io.Discard); e != nil {
			t.Fatal(e)
		}
	}
	admin("add")
	g := newGateway("localhost", path)
	cfg, _, e := g.config()
	if e != nil {
		t.Fatal(e)
	}
	a := cfg.Accounts["testuser"]
	if a.Run || a.Disabled || a.Hash == "temporary-test-password" {
		t.Fatal("defaults")
	}
	a.Until = time.Now().Add(-time.Hour)
	cfg.Accounts["testuser"] = a
	if e = writeSettings(path, cfg); e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("POST", "/login", strings.NewReader(`{"User":"testuser","Password":"temporary-test-password","Project":"demo"}`))
	rr := httptest.NewRecorder()
	g.login(rr, req)
	if rr.Code != 401 {
		t.Fatal(rr.Code)
	}
	admin("renew")
	admin("run-on")
	admin("run-off")
	raw, _ := os.ReadFile(path)
	if json.Unmarshal(raw, &cfg) != nil || cfg.Accounts["testuser"].Run || time.Now().After(cfg.Accounts["testuser"].Until) {
		t.Fatal("renew")
	}
}
func TestPreviewLimits(t *testing.T) {
	release, e := reserveRun("alice")
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	if _, e := reserveRun("alice"); e == nil {
		t.Fatal("parallel job")
	}
	args := previewArgs("example", "test", nil)
	for _, arg := range []string{"--network=none", "--cap-drop=ALL", "--user=65534:65534", "--read-only", "--memory=512m", "--pids-limit=64", "--timeout=45", "--ulimit=cpu=20:20", "--pull=never"} {
		if !slices.Contains(args, arg) {
			t.Fatal(arg)
		}
	}
	p := &project{}
	if _, e := p.play(context.Background(), command{Action: "play", Environment: "preview", Lang: "py", Text: "print(1)", Confirmed: true}, nil); e == nil {
		t.Fatal("preview outside beta")
	}
}
