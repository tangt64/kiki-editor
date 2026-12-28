package main

import (
	"context"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTUIRecoveryDraftAndReview(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	name := filepath.Join(dir, "a.txt")
	if e := os.WriteFile(name, []byte("old"), 0600); e != nil {
		t.Fatal(e)
	}
	open := func() *consoleUI {
		p, e := newProject(dir, false)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { p.root.Close() })
		m := newTerminal(p)
		m.enableRecovery()
		return m
	}
	m := open()
	pressTUI(m, tea.KeyEnter)
	typeTUI(m, "draft ")
	pressTUI(m, tea.KeyF2)
	if len(m.p.Review) != 1 {
		t.Fatal(m.View())
	}
	m.recoveryLock.Close()
	r := open()
	defer r.recoveryLock.Close()
	if !r.recoveryPending {
		t.Fatal("recovery missing")
	}
	pressTUI(r, tea.KeyEnter)
	if len(r.p.Review) != 1 || r.p.Final || r.p.Audit != nil || !r.dirty() {
		t.Fatal(r.View())
	}
	pressTUI(r, tea.KeyF2, tea.KeyF12)
	if data, _ := os.ReadFile(name); string(data) != "old" {
		t.Fatal("premature save")
	}
	pressTUI(r, tea.KeyF2)
	if data, _ := os.ReadFile(name); string(data) != "draft old" {
		t.Fatal(string(data))
	}
	if _, e := os.Stat(r.recoveryPath); !os.IsNotExist(e) {
		t.Fatal("saved checkpoint retained")
	}
}
func TestTUIRecoveryConflict(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	m := terminalFixture(t, "old")
	m.enableRecovery()
	typeTUI(m, "draft ")
	m.recoveryLock.Close()
	if e := m.p.root.WriteFile("hello.txt", []byte("external"), 0600); e != nil {
		t.Fatal(e)
	}
	r := newTerminal(m.p)
	r.enableRecovery()
	defer r.recoveryLock.Close()
	pressTUI(r, tea.KeyEnter)
	if !r.recoveryPending || !strings.Contains(r.note, "외부 변경") {
		t.Fatal(r.View())
	}
	if value, _ := m.p.read("hello.txt"); value != "external" {
		t.Fatal(value)
	}
}
func TestTUIGitAndDiagnostic(t *testing.T) {
	if _, e := exec.LookPath("git"); e != nil {
		t.Skip("git missing")
	}
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	name := filepath.Join(dir, "main.py")
	if e := os.WriteFile(name, []byte("print(1)\nprint(2)\n"), 0600); e != nil {
		t.Fatal(e)
	}
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(string(b), e)
		}
	}
	run("init", "-b", "main")
	run("config", "user.name", "KIKI Test")
	run("config", "user.email", "kiki@example.invalid")
	p, e := newProject(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	defer p.root.Close()
	p.Tools.Enabled = true
	m := newTerminal(p)
	pressTUI(m, tea.KeyEnter, tea.KeyCtrlB, tea.KeyDown, tea.KeyEnter)
	if m.panel != "git-diff" || !strings.Contains(m.gitDiff, "print(1)") {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyEnter, tea.KeyF2)
	if !m.gitView.Staged {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF6, tea.KeyEnter)
	typeTUI(m, "테스트 커밋")
	pressTUI(m, tea.KeyF2)
	if m.gitView.Head == "" || m.gitView.Dirty {
		t.Fatal(m.View())
	}
	if !m.jumpDiagnostic("main.py:2:1: error") {
		t.Fatal("no jump")
	}
	if m.pad.pos != len("print(1)\n") {
		t.Fatal(m.pad.pos)
	}
	out, e := gitRun(context.Background(), dir, "log", "-1", "--format=%s")
	if e != nil || out != "테스트 커밋" {
		t.Fatal(out, e)
	}
}
