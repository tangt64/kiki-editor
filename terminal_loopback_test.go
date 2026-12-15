package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoopbackTerminal(t *testing.T) {
	port := os.Getenv("KIKI_LOCAL_SSH_PORT")
	if port == "" {
		t.Skip()
	}
	p := devProject(t)
	args, e := p.Tools.shellArgs(terminalRequest{Shell: "ssh", Target: "127.0.0.1", Confirmed: true})
	if e != nil {
		t.Fatal(e)
	}
	known, _ := filepath.Abs(".cache/ssh-test/hosts")
	args = append([]string{args[0], "-F", "none", "-o", "BatchMode=yes", "-o", "UserKnownHostsFile=" + filepath.ToSlash(known), "-p", port}, args[1:]...)
	term, _, e := startTerminal(args, p.root.Name(), p.Tools.environment(), 80, 24)
	if e != nil {
		t.Fatal(e)
	}
	defer term.Close()
	output := make(chan string, 1)
	go func() {
		var out string
		b := make([]byte, 4096)
		for {
			n, err := term.Read(b)
			out += string(b[:n])
			if strings.Contains(out, "PTY_CONNECTED") {
				term.Write([]byte("test\r"))
				out = strings.ReplaceAll(out, "PTY_CONNECTED", "")
			}
			if err != nil || strings.Contains(out, "FIXTURE_REPLY") || strings.Contains(out, "failed") || strings.Contains(out, "error") {
				output <- out
				return
			}
		}
	}()
	select {
	case out := <-output:
		if !strings.Contains(out, "FIXTURE_REPLY") {
			t.Fatal(out)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("timeout")
	}
}
