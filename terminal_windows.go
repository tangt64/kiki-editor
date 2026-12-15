package main

import (
	"github.com/UserExistsError/conpty"
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
)

func startTerminal(args []string, dir string, env []string, cols, rows int) (terminalIO, <-chan struct{}, error) {
	line := windows.ComposeCommandLine(args)
	if strings.EqualFold(filepath.Base(args[0]), "cmd.exe") && len(args) == 5 {
		line = windows.ComposeCommandLine(args[:4]) + " \"" + args[4] + "\""
	}
	t, e := conpty.Start(line, conpty.ConPtyDimensions(cols, rows), conpty.ConPtyWorkDir(dir), conpty.ConPtyEnv(env))
	if e != nil {
		return nil, nil, e
	}
	done := make(chan struct{})
	// Keep the wait handle independent from the handles closed by ConPTY.
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(t.Pid()))
	if err != nil {
		close(done)
	} else {
		go func() { defer windows.CloseHandle(h); windows.WaitForSingleObject(h, windows.INFINITE); close(done) }()
	}
	return t, done, nil
}
