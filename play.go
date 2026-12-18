package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

func playInput(lang, text string) ([]byte, []buildStep, error) {
	if !valid(text) || strings.TrimSpace(text) == "" {
		return nil, nil, errors.New("실행할 코드가 비었거나 크기 또는 형식이 잘못되었습니다")
	}
	name := "main." + lang
	var steps []buildStep
	switch lang {
	case "py":
		steps = []buildStep{{args: []string{"python3", "-I", name}}}
	case "js":
		steps = []buildStep{{args: []string{"node", name}}}
	case "go":
		steps = []buildStep{{args: []string{"go", "run", name}, env: []string{"CGO_ENABLED=0"}}}
	case "c", "cpp":
		compiler := "gcc"
		if lang == "cpp" {
			compiler = "g++"
		}
		steps = []buildStep{{args: []string{compiler, "-Wall", name, "-o", "./build/demo"}}, {args: []string{"./build/demo"}}}
	default:
		return nil, nil, errors.New("지원하지 않는 실행 언어")
	}
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(text))}); err != nil {
		return nil, nil, err
	}
	if _, err := w.Write([]byte(text)); err != nil {
		return nil, nil, err
	}
	if err := w.Close(); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), steps, nil
}

func (p *project) play(ctx context.Context, c command, emit func(string) error) (buildResult, error) {
	preview := p.access != nil && p.access.previewRun && p.access.permit(c) && c.Action == "play"
	if (p.access != nil && !preview) || preview != (c.Environment == "preview") || (preview && len(c.Text) > 65536) {
		return buildResult{}, errors.New("체험 실행 권한 또는 코드 크기(64 KiB)를 확인하세요")
	}
	switch c.Environment {
	case "preview", "wsl", "bwrap", "podman", "docker", "wsl-podman", "wsl-docker":
	default:
		return buildResult{}, errors.New("로컬 격리 환경을 선택하세요")
	}
	archive, steps, err := playInput(c.Lang, c.Text)
	if err != nil {
		return buildResult{}, err
	}
	p.mu.Lock()
	if p.Remote != "" || p.ReadOnly || p.Busy || p.terminals > 0 || len(p.Review) > 0 || len(p.Plan) > p.Step || c.Version != p.Version || !c.Confirmed || (!preview && !p.Tools.Enabled) {
		p.mu.Unlock()
		return buildResult{}, errors.New("로컬 -tools 세션, 실행 동의, 터미널과 검토 상태를 확인하세요")
	}
	var args []string
	if !preview {
		args, err = p.Tools.sandbox(c, steps)
		if err != nil {
			p.mu.Unlock()
			return buildResult{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	p.Busy = true
	p.cancel = cancel
	p.mu.Unlock()
	defer func() { cancel(); p.mu.Lock(); p.Busy = false; p.cancel = nil; p.mu.Unlock() }()
	if preview {
		var finish func()
		args, finish, err = previewCommand(ctx, p.access.grant.Scope.User, steps)
		if err != nil {
			return buildResult{}, err
		}
		defer finish()
	}
	start := time.Now()
	log := &buildLog{send: emit}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = p.Tools.environment()
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = bytes.NewReader(archive)
	cmd.Stdout = log
	cmd.Stderr = log
	configureStop(cmd)
	err = cmd.Run()
	if ctx.Err() != nil {
		return buildResult{}, ctx.Err()
	}
	if err != nil && log.buf.Len() == 0 {
		return buildResult{}, err
	}
	return buildResult{OK: err == nil, Duration: time.Since(start).Milliseconds(), Log: log.buf.String()}, nil
}
