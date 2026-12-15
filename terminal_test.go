package main

import (
	"context"
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestShellPlans(t *testing.T) {
	info := toolsInfo{Programs: map[string]string{}, Enabled: true, WSL: "Rocky-9"}
	for _, v := range []string{"ssh", "cmd", "powershell", "pwsh", "bash", "sh", "wsl", "docker", "podman"} {
		info.Programs[v] = v
	}
	q := terminalRequest{Target: "node", Confirmed: true}
	for sh, want := range map[string]string{"ssh": "StrictHostKeyChecking=yes", "wsl": "-d node", "wsl-podman": "-d Rocky-9 --exec podman exec -it node sh", "wsl-docker": "--exec docker exec", "docker": "docker exec -it node sh", "podman": "podman exec -it node sh", "cmd": "cmd /d", "pwsh": "-NoProfile", "powershell": "-NoProfile", "bash": "bash -i", "sh": "sh -i"} {
		q.Shell = sh
		a, e := info.shellArgs(q)
		if e != nil || !strings.Contains(strings.Join(a, " "), want) {
			t.Fatal(sh, e, a)
		}
	}
	for _, v := range []terminalRequest{{Shell: "cmd"}, {Shell: "ssh", Target: "-x", Confirmed: true}, {Shell: "docker", Target: "bad;name", Confirmed: true}, {Shell: "sh", Confirmed: true, Command: "echo ok\nsecond"}, {Shell: "other", Confirmed: true}} {
		if _, e := info.shellArgs(v); e == nil {
			t.Fatal(v)
		}
	}
}
func TestTerminalAI(t *testing.T) {
	p := devProject(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"echo reviewed"}}]}`)
	})
	sh := "sh"
	if runtime.GOOS == "windows" {
		sh = "cmd"
	}
	c := command{Action: "terminalAI", Choice: "suggest", Text: "example", Lang: sh}
	if _, e := p.terminalAI(context.Background(), c); e == nil {
		t.Fatal("unconfirmed")
	}
	c.Confirmed = true
	got, e := p.terminalAI(context.Background(), c)
	if e != nil || got != "echo reviewed" || p.terminals != 0 || p.Busy {
		t.Fatal(e, got)
	}
	q := terminalRequest{Command: got, Shell: sh}
	if p.consumeSuggestion(q) {
		t.Fatal("missing approval")
	}
	q.Confirmed = true
	q.Version++
	if p.consumeSuggestion(q) {
		t.Fatal("stale version")
	}
	q.Version--
	q.Command += " changed"
	if p.consumeSuggestion(q) {
		t.Fatal("changed command")
	}
	q.Command = got
	if !p.consumeSuggestion(q) || p.consumeSuggestion(q) {
		t.Fatal("one use only")
	}
	p.Busy = true
	if _, e = p.terminalAI(context.Background(), c); e == nil {
		t.Fatal("busy")
	}
}
func TestTerminalSocket(t *testing.T) {
	p := devProject(t)
	s := httptest.NewUnstartedServer(nil)
	host := s.Listener.Addr().String()
	s.Config.Handler = handler(p, host, "unit")
	s.Start()
	defer s.Close()
	dial := func(origin string) (*websocket.Conn, error) {
		w, _, e := websocket.DefaultDialer.Dial("ws://"+host+"/terminal", http.Header{"Origin": {origin}})
		return w, e
	}
	if _, e := dial("http://example.invalid"); e == nil {
		t.Fatal("origin")
	}
	p.Tools.Enabled = false
	if _, e := dial(s.URL); e == nil {
		t.Fatal("disabled")
	}
	p.Tools.Enabled = true
	sh := "sh"
	if runtime.GOOS == "windows" {
		sh = "cmd"
	}
	if os.Getenv("KIKI_TERMINAL_WSL") != "" {
		sh = "wsl"
	}
	q := terminalRequest{Cols: 80, Rows: 20, Shell: sh, Target: os.Getenv("KIKI_TERMINAL_WSL"), Confirmed: true}
	if id := os.Getenv("KIKI_TEST_CONTAINER"); id != "" {
		p.Tools.WSL = q.Target
		q.Shell = "wsl-podman"
		q.Target = id
	}
	start := func(q terminalRequest) *websocket.Conn {
		w, e := dial(s.URL)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { w.Close() })
		w.SetReadDeadline(time.Now().Add(12 * time.Second))
		if e = w.WriteJSON(q); e != nil {
			t.Fatal(e)
		}
		return w
	}
	bad := start(q)
	if _, _, e := bad.ReadMessage(); e == nil {
		t.Fatal("invalid key")
	}
	q.Key = "unit"
	w := start(q)
	var msg map[string]any
	if e := w.ReadJSON(&msg); e != nil || msg["ready"] != true {
		t.Fatal(e, msg)
	}
	w.WriteJSON(terminalRequest{Cols: 92, Rows: 30})
	text := "echo RESULT-$((30+12))\r"
	if sh == "cmd" {
		text = "set /a 311+101\r"
	}
	w.WriteMessage(websocket.BinaryMessage, []byte(text))
	var out string
	for !strings.Contains(out, "RESULT-42") && !(sh == "cmd" && strings.Contains(out, "412")) {
		_, b, e := w.ReadMessage()
		if e != nil {
			t.Fatalf("PTY %v %.300q", e, out)
		}
		out += string(b)
		if strings.Contains(out, "\x1b[6n") {
			w.WriteMessage(websocket.BinaryMessage, []byte("\x1b[1;1R"))
			out = strings.ReplaceAll(out, "\x1b[6n", "")
		}
	}
	if e := p.act(command{Action: "edit", Changes: []change{{"main.go", code, code + "//pending"}}}); e != nil {
		t.Fatal(e)
	}
	q.Version = p.Version
	if e := start(q).ReadJSON(&msg); e != nil || msg["error"] == nil {
		t.Fatal("review", msg, e)
	}
	w.WriteMessage(websocket.BinaryMessage, []byte("echo blocked\r"))
	for {
		_, _, e := w.ReadMessage()
		if e != nil {
			if !websocket.IsCloseError(e, 1008) {
				t.Fatal(e)
			}
			break
		}
	}
}
