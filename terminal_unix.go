//go:build !windows

package main

import (
	"github.com/creack/pty"
	"os"
	"os/exec"
	"syscall"
)

type unixTerm struct {
	*os.File
	cmd *exec.Cmd
}

func (t unixTerm) Resize(x, y int) error {
	return pty.Setsize(t.File, &pty.Winsize{Cols: uint16(x), Rows: uint16(y)})
}
func (t unixTerm) Close() error {
	syscall.Kill(-t.cmd.Process.Pid, syscall.SIGHUP)
	return t.File.Close()
}
func startTerminal(args []string, dir string, env []string, cols, rows int) (terminalIO, <-chan struct{}, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = append(env, "TERM=xterm-256color")
	f, e := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if e != nil {
		return nil, nil, e
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	return unixTerm{f, cmd}, done, nil
}
