package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func terminalFixture(t *testing.T, initial string) *consoleUI {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hello.txt")
	if e := os.WriteFile(path, []byte(initial), 0600); e != nil {
		t.Fatal(e)
	}
	p, e := newProject(path, false)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { p.root.Close() })
	t.Setenv("NO_COLOR", "1")
	return newTerminal(p)
}
func pressTUI(m *consoleUI, keys ...tea.KeyType) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range keys {
		_, cmd = m.Update(tea.KeyMsg{Type: k})
	}
	return cmd
}
func typeTUI(m *consoleUI, s string) {
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
}
func assertScreen(t *testing.T, m *consoleUI) {
	t.Helper()
	rows := strings.Split(m.View(), "\n")
	if len(rows) != m.height {
		t.Fatalf("height %d: %q", len(rows), m.View())
	}
	for _, s := range rows {
		if ansi.StringWidth(s) > m.width || strings.Contains(s, "\x1b") {
			t.Fatalf("invalid row %q", s)
		}
	}
}

func TestTerminalEditorTyping(t *testing.T) {
	m := terminalFixture(t, "")
	for _, k := range []string{"q", "e", "i", "!", "f10", "한글"} {
		typeTUI(m, k)
	}
	pressTUI(m, tea.KeySpace, tea.KeyTab, tea.KeyEnter)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q\r\nF2\t한글"), Paste: true})
	if m.pad.text != "qei!f10한글 \t\nq\nF2\t한글" || m.mode != "" {
		t.Fatalf("%q %s", m.pad.text, m.mode)
	}
	pressTUI(m, tea.KeyLeft, tea.KeyBackspace)
	if !strings.HasSuffix(m.pad.text, "\t글") {
		t.Fatal(m.pad.text)
	}
	pressTUI(m, tea.KeyCtrlZ, tea.KeyCtrlY, tea.KeyCtrlZ)
	if !strings.HasSuffix(m.pad.text, "한글") {
		t.Fatal("history")
	}
	pressTUI(m, tea.KeyF4)
	typeTUI(m, "F2")
	pressTUI(m, tea.KeyEnter, tea.KeyCtrlR)
	typeTUI(m, "찾기")
	pressTUI(m, tea.KeyEnter)
	if !strings.Contains(m.pad.text, "찾기\t한글") {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF10)
	if m.mode != "quit" {
		t.Fatal("lost draft")
	}
	pressTUI(m, tea.KeyEsc, tea.KeyF3, tea.KeyEnter)
	if m.panel != "files" || !m.dirty() {
		t.Fatal("switch overwrote draft")
	}
	pressTUI(m, tea.KeyEsc, tea.KeyF7)
	if m.mode != "" {
		t.Fatal("sent dirty file")
	}
	pressTUI(m, tea.KeyCtrlEnd)
	typeTUI(m, strings.Repeat("가", 200)+"끝")
	for _, size := range [][2]int{{80, 24}, {48, 12}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		assertScreen(t, m)
		if !strings.Contains(m.View(), "끝") {
			t.Fatal(m.View())
		}
		for _, k := range []tea.KeyType{tea.KeyF1, tea.KeyF11, tea.KeyF12} {
			pressTUI(m, k)
			assertScreen(t, m)
			pressTUI(m, tea.KeyEsc)
		}
	}
	pressTUI(m, tea.KeyCtrlHome, tea.KeyDown, tea.KeyEnd, tea.KeyUp)
	if m.pad.pos != 1 {
		t.Fatal(m.pad.pos)
	}
}

func TestTerminalEditorReview(t *testing.T) {
	m := terminalFixture(t, "one\r\ntwo\r\nthree")
	p := m.p
	typeTUI(m, "첫 ")
	pressTUI(m, tea.KeyCtrlEnd)
	typeTUI(m, " 끝")
	pressTUI(m, tea.KeyF2)
	if len(p.Review) != 1 || len(p.Review[0].Blocks) != 2 {
		t.Fatal(m.View())
	}
	assertScreen(t, m)
	pressTUI(m, tea.KeyEsc)
	if !m.dirty() || len(p.Review) != 0 {
		t.Fatal("draft not restored")
	}
	pressTUI(m, tea.KeyCtrlS, tea.KeyF2, tea.KeyF12)
	if p.Final {
		t.Fatal("undecided")
	}
	if e := p.act(command{Action: "ask", Version: p.Version}); e == nil {
		t.Fatal("new request")
	}
	pressTUI(m, tea.KeyF5, tea.KeyF3, tea.KeyF8, tea.KeyF12)
	if !p.Final || strings.Contains(m.View(), " 끝") || !strings.Contains(m.View(), "첫 one") {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF3)
	if p.Final {
		t.Fatal("back")
	}
	pressTUI(m, tea.KeyF12)
	if got, _ := p.read("hello.txt"); got != m.base {
		t.Fatal("early save")
	}
	pressTUI(m, tea.KeyF2)
	if got, _ := p.read("hello.txt"); got != "첫 one\r\ntwo\r\nthree" || m.dirty() {
		t.Fatal(got, m.View())
	}
	typeTUI(m, "discard")
	pressTUI(m, tea.KeyF8, tea.KeyF9)
	typeTUI(m, "Y")
	if len(p.Review) != 0 || m.dirty() || strings.Contains(m.base, "discard") {
		t.Fatal("discard")
	}
	typeTUI(m, "race")
	pressTUI(m, tea.KeyF2, tea.KeyF2, tea.KeyF12)
	if err := p.root.WriteFile("hello.txt", []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	pressTUI(m, tea.KeyF2)
	if got, _ := p.read("hello.txt"); got != "external" || !p.Final {
		t.Fatal("overwrote external change")
	}
}

func TestTerminalEditorModel(t *testing.T) {
	m := terminalFixture(t, "original")
	mockStream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, chunk+done) })
	pressTUI(m, tea.KeyF7)
	typeTUI(m, "내용 변경")
	next := pressTUI(m, tea.KeyF2)
	for m.mode == "busy" {
		_, next = m.Update(next())
	}
	if len(m.p.Review) != 1 || m.direct {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF2, tea.KeyF12)
	if !m.p.Final || !strings.Contains(m.View(), "first!") {
		t.Fatal(m.View())
	}
	if value, _ := m.p.read("hello.txt"); value != "original" {
		t.Fatal("saved before approval")
	}
	pressTUI(m, tea.KeyF2)
	if value, _ := m.p.read("hello.txt"); value != "first!" {
		t.Fatal(value, m.View())
	}
}

func TestTerminalEditorAutoReview(t *testing.T) {
	m := terminalFixture(t, "original")
	m.autoReview = true
	m.p.Reviewer = "mock"
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "Independently review") {
			mockAnswer(w, `[{"Status":"pass","Evidence":"first! matches"}]`)
		} else {
			io.WriteString(w, chunk+done)
		}
	})
	pressTUI(m, tea.KeyF7)
	typeTUI(m, "change text")
	next := pressTUI(m, tea.KeyF2)
	for m.mode == "busy" {
		_, next = m.Update(next())
	}
	if m.p.Audit == nil || m.p.Audit.Checks[0].Status != "pass" {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyCtrlE)
	if !strings.Contains(m.View(), "실행 근거 · 미검사") {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyEsc)
	next = pressTUI(m, tea.KeyF3)
	if m.p.Audit != nil {
		t.Fatal("stale evidence")
	}
	for m.mode == "busy" {
		_, next = m.Update(next())
	}
	if value, _ := m.p.read("hello.txt"); value != "original" {
		t.Fatal(value)
	}
}

func TestTerminalEditorCancelRetry(t *testing.T) {
	m := terminalFixture(t, "original")
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	pressTUI(m, tea.KeyF7)
	typeTUI(m, "preserve this request")
	next := pressTUI(m, tea.KeyF2)
	<-started
	pressTUI(m, tea.KeyF2)
	for m.mode == "busy" {
		_, next = m.Update(next())
	}
	if len(m.p.Review) != 0 || m.retryAction != "ask" {
		t.Fatal(m.View())
	}
	if m.p.Busy {
		t.Fatal("generation remained busy after cancellation")
	}
	pressTUI(m, tea.KeyF7)
	if m.input.Value() != "preserve this request" {
		t.Fatal(m.input.Value())
	}
	pressTUI(m, tea.KeyEsc)
	if value, _ := m.p.read("hello.txt"); value != "original" {
		t.Fatal(value)
	}
}

func TestTerminalEditorFolder(t *testing.T) {
	p := devProject(t)
	m := newTerminal(p)
	if m.panel != "files" {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyDown, tea.KeyEnter)
	if m.index != 1 || m.panel != "" {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF7)
	if m.mode != "ask" {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyEsc)
	p.ReadOnly = true
	typeTUI(m, "x")
	pressTUI(m, tea.KeyF2, tea.KeyF5, tea.KeyF7)
	if m.dirty() || m.mode != "" || !strings.Contains(m.View(), "읽기 전용") {
		t.Fatal(m.View())
	}
}

func TestTerminalProjectMultiReview(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, e := newProject(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	defer p.root.Close()
	m := newTerminal(p)
	pressTUI(m, tea.KeyEnter)
	typeTUI(m, "draft")
	m.switchFile("b.txt")
	m.switchFile("a.txt")
	if !m.dirty() || !strings.HasPrefix(m.pad.text, "draft") {
		t.Fatal("lost draft")
	}
	pressTUI(m, tea.KeyCtrlZ)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, chunk+done) })
	pressTUI(m, tea.KeyF7, tea.KeyF3, tea.KeyDown, tea.KeySpace, tea.KeyEnter)
	typeTUI(m, "change both files")
	next := pressTUI(m, tea.KeyF2)
	for m.mode == "busy" {
		_, next = m.Update(next())
	}
	if len(p.Review) != 2 {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF2, tea.KeyF12)
	if p.Final {
		t.Fatal("unreviewed file accepted")
	}
	pressTUI(m, tea.KeyF5, tea.KeyF2, tea.KeyF12)
	if !p.Final {
		t.Fatal(m.View())
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		if value, _ := p.read(name); value != "original" {
			t.Fatal(value)
		}
	}
	pressTUI(m, tea.KeyF2)
	for _, name := range []string{"a.txt", "b.txt"} {
		if value, _ := p.read(name); value != "first!" {
			t.Fatal(name, value)
		}
	}
	m.switchFile("b.txt")
	if m.pad.text != "first!" {
		t.Fatal("stale tab")
	}
	typeTUI(m, "local draft")
	m.switchFile("a.txt")
	typeTUI(m, "second draft")
	pressTUI(m, tea.KeyF2, tea.KeyF9)
	typeTUI(m, "Y")
	m.switchFile("b.txt")
	if !strings.Contains(m.pad.text, "local draft") {
		t.Fatal("discard overwrote unrelated draft")
	}
}

func TestTerminalProjectFileManagement(t *testing.T) {
	dir := t.TempDir()
	p, e := newProject(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	defer p.root.Close()
	m := newTerminal(p)
	pressTUI(m, tea.KeyCtrlD)
	typeTUI(m, "src")
	pressTUI(m, tea.KeyF2)
	pressTUI(m, tea.KeyCtrlN)
	typeTUI(m, "src/hello.txt")
	pressTUI(m, tea.KeyF2)
	if len(p.Files) != 1 || p.Files[0] != "src/hello.txt" {
		t.Fatal(m.View())
	}
	pressTUI(m, tea.KeyF3, tea.KeyCtrlR)
	m.input.SetValue("src/renamed.txt")
	pressTUI(m, tea.KeyF2)
	if _, err := p.root.Stat("src/renamed.txt"); err != nil {
		t.Fatal(err, m.View())
	}
	if _, err := p.root.Stat("src/hello.txt"); !os.IsNotExist(err) {
		t.Fatal("old name exists")
	}
	pressTUI(m, tea.KeyF11)
	m.pick = 7
	pressTUI(m, tea.KeyEnter)
	typeTUI(m, "secret-example")
	if strings.Contains(m.View(), "secret-example") {
		t.Fatal("key exposed")
	}
	pressTUI(m, tea.KeyEsc)
	if m.secretInput != "" {
		t.Fatal("key retained")
	}
}
