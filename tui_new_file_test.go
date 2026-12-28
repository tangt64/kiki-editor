package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenNewTerminalFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "new.txt")
	resolved, err := openNewTerminalFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(resolved); err != nil || len(data) != 0 {
		t.Fatal("expected an empty file", err)
	}
	if err = os.WriteFile(resolved, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = openNewTerminalFile(name); err == nil {
		t.Fatal("overwrote existing file")
	}
	if data, _ := os.ReadFile(resolved); string(data) != "keep" {
		t.Fatal("source changed")
	}
	if _, err = openNewTerminalFile(filepath.Join(filepath.Dir(name), "missing", "new.txt")); err == nil {
		t.Fatal("created missing directory")
	}
}
