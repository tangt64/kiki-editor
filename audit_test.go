package main

import (
	"context"
	"encoding/json"
	tea "github.com/charmbracelet/bubbletea"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mockAnswer(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"usage": map[string]int{"total_tokens": 12}, "choices": []any{map[string]any{"message": map[string]string{"content": text}, "finish_reason": "stop"}}})
}
func TestAuditLoop(t *testing.T) {
	p := devProject(t)
	p.Reviewer = "mock"
	changed := strings.Replace(code, "return \"KIKI\"", "return \"bad\"", 1) + "\n// additional\n"
	fixed := code + "\n// additional\n"
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "Independently review") {
			if strings.Contains(string(b), "bad") {
				mockAnswer(w, `[{"Status":"fail","Severity":"error","Path":"main.go","Line":3,"Evidence":"empty case","Example":"greet()"}]`)
			} else {
				mockAnswer(w, `[{"Status":"pass","Evidence":"fixed"}]`)
			}
		} else if strings.Contains(string(b), "Break the request") {
			mockAnswer(w, `["empty case"]`)
		} else if strings.Contains(string(b), "repair now") {
			mockAnswer(w, fixed)
		} else {
			mockAnswer(w, changed)
		}
	})
	c := command{Action: "criteria", Confirmed: true, Text: "empty case"}
	if state, e := p.audit(t.Context(), c); e != nil || len(state.Audit.Requirements) != 1 {
		t.Fatal(e)
	}
	c.Action = "ask"
	c.Paths = []string{"main.go"}
	send := func(token) error { return nil }
	if e := p.generate(t.Context(), c, send); e != nil {
		t.Fatal(e)
	}
	audit := func() ReviewState {
		a, e := p.audit(t.Context(), command{Action: "audit", Choice: p.Candidate, Version: p.Version, Text: "empty case", Confirmed: true})
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	if !audit().Audit.Blocked || audit().Calls != 2 || p.Tokens != 24 {
		t.Fatal("review cache")
	}
	for _, h := range p.Review[0].Blocks {
		decide(t, p, h.ID, "keep")
	}
	do(t, p, "final")
	if p.act(command{Action: "approve", Version: p.Version}) == nil {
		t.Fatal("approval bypass")
	}
	if e := p.generate(t.Context(), command{Action: "rewrite", Choice: "repair", Text: "repair now", Version: p.Version}, send); e != nil {
		t.Fatal(e)
	}
	if audit().Audit.Blocked || p.Previous == nil || p.Previous.Audit == nil || !p.Previous.Audit.Blocked || p.Previous.Candidate == p.Candidate {
		t.Fatal("repair")
	}
	if v, _ := p.read("main.go"); v != code {
		t.Fatal("early save")
	}
	if p.generate(t.Context(), command{Action: "ask", Version: p.Version}, send) == nil {
		t.Fatal("next request")
	}
	for _, h := range p.Review[0].Blocks {
		decide(t, p, h.ID, "keep")
	}
	do(t, p, "final")
	do(t, p, "approve")
	if v, _ := p.read("main.go"); v != fixed || len(p.History) < 3 {
		t.Fatal("history or save")
	}
}
func TestAuditStale(t *testing.T) {
	p := devProject(t)
	p.Reviewer = "mock"
	if e := p.act(command{Action: "edit", Changes: []change{{"main.go", code, "// hi\n" + code + "// test"}}}); e != nil {
		t.Fatal(e)
	}
	begin, release := make(chan struct{}), make(chan struct{})
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		close(begin)
		<-release
		mockAnswer(w, `[{"Status":"pass","Evidence":"ok"}]`)
	})
	done := make(chan error)
	go func() {
		_, e := p.audit(context.Background(), command{Action: "audit", Choice: p.Candidate, Version: p.Version, Text: "test", Confirmed: true})
		done <- e
	}()
	<-begin
	p.mu.Lock()
	decide(t, p, p.Review[0].Blocks[0].ID, "exclude")
	p.mu.Unlock()
	close(release)
	if <-done == nil || p.Audit != nil || strings.Contains(p.candidates()["main.go"], "// hi") {
		t.Fatal("stale review")
	}
}
func TestConsoleFlow(t *testing.T) {
	p := devProject(t)
	t.Setenv("NO_COLOR", "1")
	m := &consoleUI{p: p, index: 1, width: 42, height: 10}
	m.load()
	press := func(k string) { m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}) }
	press("e")
	m.input.SetValue(code + "// 한글")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if len(p.Review) == 0 || !strings.Contains(m.View(), "한글") {
		t.Fatal(m.View())
	}
	press("y")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	press("s")
	v, _ := p.read("main.go")
	if v != code+"// 한글" {
		t.Fatal(v)
	}
}

func TestConsoleModel(t *testing.T) {
	p := devProject(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, chunk+done) })
	m := &consoleUI{p: p, index: 1, width: 36, height: 10}
	m.load()
	press := func(key string) { m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}) }
	press("i")
	m.input.SetValue("한글 요청")
	_, next := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	for m.mode == "busy" {
		msg := next()
		_, next = m.Update(msg)
	}
	if len(p.Review) != 1 {
		t.Fatal(m.note)
	}
	for range p.Review[0].Blocks {
		press("y")
		press("]")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	press("s")
	if m.mode != "override" {
		t.Fatal("syntax approval bypass")
	}
	if v, _ := p.read("main.go"); v != code {
		t.Fatal("early write")
	}
	press("Y")
	if v, _ := p.read("main.go"); v != "first!" {
		t.Fatal(v)
	}
}
func TestRemoteRestrictions(t *testing.T) {
	r := remoteProfile{Alias: "server", Root: "/work folder"}
	if a := r.command("prod", 5000, true, false); !strings.Contains(a, "-readonly") || strings.Contains(a, "-tools") {
		t.Fatal(a)
	}
	p := devProject(t)
	p.ReadOnly = true
	p.Tools = findTools(false)
	request := httptest.NewRequest("POST", "http://local/api", strings.NewReader(`{"Action":"run","Confirmed":true}`))
	request.Header.Set("X-Kiki", "test")
	w := httptest.NewRecorder()
	handler(p, "local", "test").ServeHTTP(w, request)
	if w.Code != 403 || p.act(command{Action: "edit"}) == nil {
		t.Fatal("read only")
	}
}
func TestRegressionIsolation(t *testing.T) {
	if os.Getenv("KIKI_WSL") == "" {
		t.Skip()
	}
	p := devProject(t)
	test := "package main\nimport \"testing\"\nfunc TestEdge(t *testing.T){if greet()!=\"KIKI\"{t.Fatal(\"boundary\")}}"
	if e := os.WriteFile(filepath.Join(p.root.Name(), "main_test.go"), []byte(test), 0600); e != nil {
		t.Fatal(e)
	}
	if e := p.scan(); e != nil {
		t.Fatal(e)
	}
	bad := strings.Replace(code, "KIKI", "broken", 1)
	if e := os.WriteFile(filepath.Join(p.root.Name(), "main.go"), []byte(bad), 0600); e != nil {
		t.Fatal(e)
	}
	if e := p.act(command{Action: "edit", Changes: []change{{"main.go", bad, code + "\n// end"}}}); e != nil {
		t.Fatal(e)
	}
	verify := func(want bool) {
		res, e := p.build(t.Context(), command{Action: "verify", Path: "main.go", Confirmed: true, Version: p.Version, buildOptions: buildOptions{Environment: "wsl"}}, func(string) error { return nil })
		if e != nil || res.OK != want || !want && !strings.Contains(res.Log, "boundary") {
			t.Fatal(e, res)
		}
		if v, _ := p.read("main.go"); v != bad {
			t.Fatal("original changed")
		}
	}
	verify(true)
	if p.Execution == nil || p.Execution.Tests["TestEdge"] != "pass" {
		t.Fatal("missing named evidence", p.Execution)
	}
	decide(t, p, p.Review[0].Blocks[0].ID, "exclude")
	if p.Execution != nil || p.Previous == nil {
		t.Fatal("stale execution")
	}
	verify(false)
	if p.Execution.Tests["TestEdge"] != "fail" {
		t.Fatal("missing failure", p.Execution)
	}
}
