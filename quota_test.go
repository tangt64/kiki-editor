package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBetaStorageQuota(t *testing.T) {
	t.Setenv("KIKI_BETA_STORAGE_MIB", "1")
	dir := t.TempDir()
	file := filepath.Join(dir, "demo.txt")
	if e := os.WriteFile(file, []byte("ok"), 0600); e != nil {
		t.Fatal(e)
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	p := &project{root: root, private: t.TempDir()}
	p.Beta = true
	path := filepath.Join(p.private, "saved.json")
	if e = p.savePrivate(path, strings.Repeat("x", 1048576)); !errors.Is(e, quotaFull) {
		t.Fatal(e)
	}
	if e = p.savePrivate(path, "demo"); e != nil {
		t.Fatal(e)
	}
	if size, err := p.usedBytes(); size != 8 || err != nil {
		t.Fatal(size, err)
	}
	if err, _ := p.approveFiles([]change{{Path: "demo.txt", Base: "ok", Text: strings.Repeat("x", 1048576)}}, "test"); !errors.Is(err, quotaFull) {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); string(data) != "ok" {
		t.Fatal("original changed")
	}
}
