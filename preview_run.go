package main

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// One running job per account across tabs and logins. Never send a workspace,
// model credentials or a container socket into a Playground job.
var previewSlots = make(chan struct{}, 4)
var previewUsers sync.Map

func reserveRun(user string) (func(), error) {
	if _, busy := previewUsers.LoadOrStore(user, true); busy {
		return nil, errors.New("이미 실행 중인 실험이 있습니다")
	}
	select {
	case previewSlots <- struct{}{}:
		return func() { <-previewSlots; previewUsers.Delete(user) }, nil
	default:
		previewUsers.Delete(user)
		return nil, errors.New("실행 공간이 가득 찼습니다")
	}
}
func previewArgs(image, name string, steps []buildStep) []string {
	return []string{"run", "--name", name, "--rm", "-i", "--pull=never", "--network=none", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--read-only", "--read-only-tmpfs=false", "--pids-limit=64", "--memory=512m", "--memory-swap=512m", "--ulimit=cpu=20:20", "--timeout=45", "--log-driver=none", "--user=65534:65534", "--tmpfs", "/tmp:rw,exec,size=256m,mode=1777", "--tmpfs", "/work:rw,exec,size=64m,mode=1777", "-w", "/work", "-e", "HOME=/tmp", "-e", "GOMAXPROCS=2", "-e", "GOPROXY=off", "-e", "GOTOOLCHAIN=local", "--entrypoint=/bin/sh", image, "-c", sandboxScript(steps, "20")}
}
func previewCommand(ctx context.Context, user string, steps []buildStep) ([]string, func(), error) {
	image := os.Getenv("KIKI_BETA_IMAGE")
	if !regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._/@:-]{0,220}$").MatchString(image) {
		return nil, nil, errors.New("관리자 지정 이미지가 필요합니다")
	}
	prefix := []string{"podman"}
	if runtime.GOOS == "windows" {
		distro := os.Getenv("KIKI_WSL")
		if distro == "" {
			return nil, nil, errors.New("WSL 미설정")
		}
		prefix = []string{"wsl.exe", "-d", distro, "--exec", "podman"}
	}
	release, e := reserveRun(user)
	if e != nil {
		return nil, nil, e
	}
	run := func(ctx context.Context, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, prefix[0], append(prefix[1:], args...)...)
		cmd.Env = toolsInfo{}.environment()
		cmd.WaitDelay = time.Second
		return cmd
	}
	check, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, e := run(check, "info", "--format", "{{.Host.Security.Rootless}}/{{.Host.CgroupsVersion}}").Output()
	if e != nil || strings.TrimSpace(string(out)) != "true/v2" {
		release()
		return nil, nil, errors.New("rootless Podman과 cgroup v2를 확인하세요")
	}
	name := "kiki-preview-" + strings.ToLower(rand.Text())
	args := previewArgs(image, name, steps)
	if runtime.GOOS != "windows" {
		args = append([]string{"run", "--cpus=1"}, args[1:]...)
	}
	return append(prefix, args...), func() {
		defer release()
		cleanup, stop := context.WithTimeout(context.Background(), 6*time.Second)
		defer stop()
		_ = run(cleanup, "rm", "-f", "--ignore", name).Run()
	}, nil
}
