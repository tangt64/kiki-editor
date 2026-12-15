package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var readOnly = flag.Bool("readonly", false, "read only workspace")
var remoteLabel = flag.String("workspace", "", "remote workspace label")
var tunnel = flag.Bool("tunnel", false, "exit when SSH disconnects")
var labPort = flag.Int("lab-preview", 0, "authorized lab preview port")
var listenPort = flag.Int("port", 0, "loopback port")

func waitDisconnect(s *http.Server) { io.Copy(io.Discard, os.Stdin); s.Close() }

type remoteProfile struct {
	preview            int
	Alias, Root        string
	Writable, Favorite bool
}

var safeRemotePath = regexp.MustCompile("^[a-zA-Z0-9_./ -]+$")

func (r remoteProfile) valid() bool {
	return terminalTarget.MatchString(r.Alias) && safeRemotePath.MatchString(r.Root) && path.IsAbs(r.Root) && path.Clean(r.Root) == r.Root
}
func (r remoteProfile) command(name string, port int, tools, tui bool) string {
	a := []string{"kiki", "-workspace", name}
	if tui {
		a = append(a, "-tui")
	} else {
		a = append(a, "-gui", "-tunnel", "-port", fmt.Sprint(port))
	}
	if !r.Writable {
		a = append(a, "-readonly")
	} else if tools {
		a = append(a, "-tools")
	}
	if r.preview > 0 {
		a = append(a, "-lab-preview", fmt.Sprint(r.preview))
	}
	return shellArgs(append(a, r.Root))
}
func profilesPath() (string, error) {
	dir, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	dir = filepath.Join(dir, "kiki-editor")
	if folder := os.Getenv("KIKI_CONFIG_HOME"); folder != "" {
		dir = folder
	}
	return filepath.Join(dir, "servers.json"), nil
}
func loadProfiles() (map[string]remoteProfile, error) {
	cfg, e := profilesPath()
	if e != nil {
		return nil, e
	}
	items := map[string]remoteProfile{}
	if b, err := os.ReadFile(cfg); err == nil {
		if json.Unmarshal(b, &items) != nil || items == nil {
			return nil, errors.New("서버 설정 오류")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return items, nil
}
func remote(name, register string, list, fav, write, browse bool, download string, forward int, tools, tui, desktop bool, args []string) error {
	cfg, e := profilesPath()
	if e != nil {
		return e
	}
	dir := filepath.Dir(cfg)
	items, e := loadProfiles()
	if e != nil {
		return e
	}
	if list {
		var rows []string
		for k, p := range items {
			mark := "·"
			if p.Favorite {
				mark = "*"
			}
			rows = append(rows, fmt.Sprintf("%s %s %s %s writable=%t", mark, k, p.Alias, p.Root, p.Writable))
		}
		sort.Strings(rows)
		fmt.Println(strings.Join(rows, "\n"))
		return nil
	}
	if register != "" {
		if len(args) != 2 || !terminalTarget.MatchString(register) {
			return errors.New("-register NAME SSH_ALIAS /absolute/project")
		}
		r := remoteProfile{Alias: args[0], Root: args[1], Writable: write, Favorite: fav}
		if !r.valid() {
			return errors.New("SSH 별칭과 절대 경로를 확인하세요")
		}
		if e = os.MkdirAll(dir, 0700); e != nil {
			return e
		}
		items[register] = r
		data, _ := json.MarshalIndent(items, "", "  ")
		f, err := os.CreateTemp(dir, "servers-")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, e = f.Write(data)
		if err := f.Close(); err != nil {
			return err
		}
		if e != nil {
			return e
		}
		return os.Rename(f.Name(), cfg)
	}
	r, ok := items[name]
	if !ok || !r.valid() || !terminalTarget.MatchString(name) {
		return errors.New("등록된 서버를 확인하세요 (-profiles)")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := connectProfile(ctx, r, name, forward, tools, tui, browse, download, os.Stdout, func(line string) error {
		if desktop {
			defer cancel()
			return desktopWindow(line)
		}
		fmt.Println("SSH 연결 ·", name)
		if forward > 0 {
			fmt.Printf("서비스 http://127.0.0.1:%d/\n", forward)
		}
		fmt.Println(line)
		return nil
	})
	if ctx.Err() != nil && desktop {
		return nil
	}
	return err
}
func connectProfile(ctx context.Context, r remoteProfile, name string, forward int, tools, tui, browse bool, download string, output io.Writer, ready func(string) error) error {
	var e error
	opts := []string{"-o", "ConnectTimeout=10", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ForwardAgent=no"}
	if cfg := os.Getenv("KIKI_SSH_CONFIG"); cfg != "" {
		opts = append(opts, "-F", cfg)
	}
	if browse || download != "" {
		command := "ls -la \"" + r.Root + "\"\n"
		var dest, artifact string
		if download != "" {
			if !safeRemotePath.MatchString(download) || !filepath.IsLocal(download) || path.Clean(download) != download || strings.HasPrefix(download, "/") {
				return errors.New("프로젝트의 상대 경로를 지정하세요")
			}
			dest = path.Base(download)
			if _, err := os.Lstat(dest); !os.IsNotExist(err) {
				return errors.New("동일한 이름의 파일이 존재합니다")
			}
			tmp, err := os.MkdirTemp(".", "kiki-download-")
			if err != nil {
				return err
			}
			defer os.Remove(tmp)
			defer os.Remove(filepath.Join(tmp, "artifact"))
			command = "get \"" + path.Join(r.Root, download) + "\" \"" + filepath.ToSlash(tmp) + "/artifact\"\n"
			artifact = filepath.Join(tmp, "artifact")
		}
		c := exec.CommandContext(ctx, "sftp", append(opts, "-b", "-", r.Alias)...)
		c.Stdin = strings.NewReader(command)
		c.Stdout = output
		c.Env = (toolsInfo{}).environment()
		c.Stderr = os.Stderr
		if e = c.Run(); e != nil {
			return e
		}
		if dest != "" {
			src, err := os.Open(artifact)
			if err != nil {
				return err
			}
			defer src.Close()
			file, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = io.Copy(file, src)
			if closeErr := file.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				os.Remove(dest)
			}
			return err
		}
		return nil
	}
	if forward < 0 || forward > 65535 || forward > 0 && !r.Writable {
		return errors.New("포트 또는 쓰기 권한 확인")
	}
	opts = append(opts, "-o", "ExitOnForwardFailure=yes", "-o", "ServerAliveInterval=15")
	bind := func(n int) { opts = append(opts, "-L", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", n, n)) }
	if forward > 0 {
		bind(forward)
	}
	port := 0
	if !tui {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return err
		}
		port = l.Addr().(*net.TCPAddr).Port
		l.Close()
		bind(port)
		opts = append(opts, "-T")
	} else {
		opts = append(opts, "-tt")
	}
	c := exec.CommandContext(ctx, "ssh", append(opts, r.Alias, r.command(name, port, tools, tui))...)
	c.Env = (toolsInfo{}).environment()
	c.Stderr = os.Stderr
	if tui {
		c.Stdin = os.Stdin
		c.Stdout = os.Stdout
		return c.Run()
	}
	input, e := c.StdinPipe()
	if e != nil {
		return e
	}
	defer input.Close()
	out, e := c.StdoutPipe()
	if e != nil {
		return e
	}
	if e = c.Start(); e != nil {
		return e
	}
	defer func() {
		if c.ProcessState == nil {
			c.Process.Kill()
			c.Wait()
		}
	}()
	prefix := fmt.Sprintf("http://127.0.0.1:%d/#", port)
	scan := bufio.NewScanner(out)
	for scan.Scan() {
		line := scan.Text()
		if strings.HasPrefix(line, prefix) && terminalTarget.MatchString(strings.TrimPrefix(line, prefix)) {
			if err := ready(line); err != nil {
				return err
			}
			break
		}
	}
	for scan.Scan() {
	}
	return c.Wait()
}
func (p *project) gitDiff(ctx context.Context, file string) (string, error) {
	p.mu.Lock()
	ok := p.allowed[file]
	p.mu.Unlock()
	if !ok {
		return "", errors.New("파일 선택 오류")
	}
	cmd := exec.CommandContext(ctx, "git", "--no-pager", "-c", "core.fsmonitor=false", "diff", "--no-ext-diff", "--no-textconv", "HEAD", "--", file)
	cmd.Dir = p.root.Name()
	cmd.Env = p.Tools.environment()
	var log cappedLog
	cmd.Stdout = &log
	if e := cmd.Run(); e != nil {
		return "", e
	}
	return log.String(), nil
}
