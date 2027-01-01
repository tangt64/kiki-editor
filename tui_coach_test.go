package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestTUIHintRevision(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	p, fresh := pendingFixture(t)
	p.ReviewHints = map[int]reviewHint{0: {Line: 1, Path: "a.go", Topic: "value", Level: 2, Test: "TestValue"}}
	storeDraft(t, p)
	q := fresh()
	m := newTerminal(q)
	m.openLocker(0, true)
	pressTUI(m, tea.KeyEnter, tea.KeyF1, tea.KeyF4)
	if !strings.Contains(m.View(), "힌트 2/3") || !strings.Contains(m.View(), "TestValue") {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF3)
	if m.mode != "revise" {
		t.Fatal(m.View())
	}
	m.input.SetValue("X\nb\nC\n")
	pressTUI(m, tea.KeyF2)
	if m.mode != "" || !q.ReviewHints[0].Earlier || q.Final || q.Execution != nil {
		t.Fatal(m.View(), q.ReviewHints)
	}
	checkDisk(t, q, "a\nb\nc\n", "other\r\n")
	j, err := q.readJournal()
	if err != nil {
		t.Fatal(err)
	}
	r := fresh()
	if err = restoreDraft(r, j); err != nil || !r.ReviewHints[0].Earlier || r.ReviewHints[0].Level != 2 {
		t.Fatal(err)
	}
	if text, _ := r.Review[0].selected(); text != "X\nb\nC\n" {
		t.Fatal(text)
	}
}
