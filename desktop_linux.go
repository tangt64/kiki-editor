package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func desktopKey(bool) error {
	return errors.New("Linux에서는 환경 변수로 모델 키를 설정하세요")
}

func desktopStartupError(err error) { fmt.Fprintln(os.Stderr, err) }

func runDesktop(path string, enabled bool) error {
	if path == "" {
		path = "."
	}
	p, err := newProject(path, false)
	if err != nil {
		return err
	}
	defer p.root.Close()
	p.client = "GUI"
	defer p.closeLinks()
	p.Tools = findTools(enabled && !p.ReadOnly)
	p.PythonSuite = p.suiteEnabled()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	host, key := listener.Addr().String(), rand.Text()
	server := &http.Server{Handler: handler(p, host, key), ReadHeaderTimeout: 10 * time.Second}
	go server.Serve(listener)
	defer server.Close()
	return desktopWindow("http://" + host + "/#" + key)
}

func desktopWindow(url string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	helper := filepath.Join(filepath.Dir(exe), "kiki-webview")
	cmd := exec.Command(helper)
	cmd.Stdin = strings.NewReader(url + "\n")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("WebKitGTK 데스크톱 실행 실패: %w", err)
	}
	return nil
}
