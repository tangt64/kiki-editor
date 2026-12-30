package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestTUIPendingHandoff(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	p, fresh := pendingFixture(t)
	m := newTerminal(p)
	m.panel = ""
	p.codeThreads[0].Turns = []codeTurn{{Client: "WEB", Level: "초급", Question: "why?", Answer: "Because"}}
	pressTUI(m, tea.KeyF1, tea.KeyF5)
	if m.panel != "locker" {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF2)
	if !p.PendingQA {
		t.Fatal(m.note)
	}
	q := fresh()
	next := newTerminal(q)
	next.enableRecovery()
	if next.recoveryLock != nil {
		defer next.recoveryLock.Close()
	}
	if !strings.Contains(next.View(), "문답 1개") {
		t.Fatal(next.View())
	}
	pressTUI(next, tea.KeyEnter, tea.KeyF1, tea.KeyF8)
	if !strings.Contains(next.View(), "Because") {
		t.Fatal(next.View())
	}
	pressTUI(next, tea.KeyEsc, tea.KeyF2, tea.KeyF5, tea.KeyF2, tea.KeyF12)
	checkDisk(t, q, "a\nb\nc\n", "other\r\n")
	if !q.Final {
		t.Fatal(next.View())
	}
	pressTUI(next, tea.KeyF2)
	// The synthetic a.go lines are not legal Go. A syntax exception must be explicit.
	if m2 := next.mode; m2 == "override" {
		checkDisk(t, q, "a\nb\nc\n", "other\r\n")
		typeTUI(next, "Y")
	}
	if len(q.Review) > 0 {
		t.Fatal(next.View())
	}
	checkDisk(t, q, "A\nb\nC\n", "other\r\n")
	if old, e := p.readJournal(); e != nil || old.Digest != "" {
		t.Fatal("draft remains", e)
	}
}
