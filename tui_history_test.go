package main

import (
	"net/http"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func finishHistoryInput(t *testing.T, m *consoleUI, text string) {
	t.Helper()
	typeTUI(m, text)
	cmd := pressTUI(m, tea.KeyF2)
	for m.mode == "busy" {
		if cmd == nil {
			t.Fatal("missing background command")
		}
		_, cmd = m.Update(cmd())
	}
}

func TestTUIHistoryAcrossSessions(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("NO_COLOR", "1")
	p := fixture(t)
	seedHistory(t, p)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) { mockAnswer(w, "후속 답변") })
	t.Setenv("KIKI_STREAM", "0")
	m := newTerminal(p)
	pressTUI(m, tea.KeyEnter, tea.KeyF8)
	if !strings.Contains(m.View(), "Example answer") {
		t.Fatal(m.View())
	}
	version := p.Version
	pressTUI(m, tea.KeyF3, tea.KeyF2)
	finishHistoryInput(t, m, "이 블록을 설명해 줘")
	if m.historyThread() == nil || len(m.historyThread().Turns) != 2 || p.Version != version {
		t.Fatal(m.View())
	}
	turn := m.historyThread().Turns[1]
	if turn.Client != "TUI" || turn.Answer != "후속 답변" || turn.Level != m.history.level {
		t.Fatal(turn)
	}
	m = newTerminal(p)
	pressTUI(m, tea.KeyEnter, tea.KeyF8, tea.KeyF4)
	finishHistoryInput(t, m, "후속")
	if !m.history.searching || len(m.history.view.Threads) != 1 {
		t.Fatal(m.View())
	}
	m.width, m.height = 24, 9
	assertScreen(t, m)
	pressTUI(m, tea.KeyEnter, tea.KeyF9)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Y"), Paste: true})
	pressTUI(m, tea.KeyEsc, tea.KeyF5)
	if m.historyThread() == nil || m.history.level != turn.Level {
		t.Fatal("lost history or level")
	}
	pressTUI(m, tea.KeyF7)
	typeTUI(m, "Y")
	if m.history.view.Enabled || m.historyThread() == nil {
		t.Fatal("disable must retain history")
	}
	pressTUI(m, tea.KeyF9)
	typeTUI(m, "Y")
	if m.historyThread() != nil {
		t.Fatal(m.View())
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
}

func TestTUIHistoryPendingRewrite(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("NO_COLOR", "1")
	p := fixture(t)
	m := newTerminal(p)
	pressTUI(m, tea.KeyEnter)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		mockAnswer(w, "a\nrevised\nc\n")
	})
	t.Setenv("KIKI_STREAM", "0")
	in := batch()[:1]
	p.start(in, exactProposals(in), "first", "")
	p.beginCodeThreads()
	p.refreshReview()
	version := p.Version
	pressTUI(m, tea.KeyF1, tea.KeyF8)
	if m.historyThread() == nil {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF2)
	finishHistoryInput(t, m, "변경 이유를 설명해 줘")
	if len(m.historyThread().Turns) != 1 || p.Version != version || p.Final {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF6)
	finishHistoryInput(t, m, "이 설명을 반영해 줘")
	if p.Version == version || len(p.Review) != 1 || p.Final || p.Review[0].Blocks[0].Decision != "" {
		t.Fatal(m.View())
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
	decide(t, p, 0, "keep")
	do(t, p, "final")
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
	do(t, p, "approve")
	checkDisk(t, p, "a\nrevised\nc\n", "other\r\n")
}
