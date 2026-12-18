package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type recentProject struct {
	Path string
	Star bool
}

var recentMu sync.Mutex

func recents(action, path string) ([]recentProject, error) {
	recentMu.Lock()
	defer recentMu.Unlock()
	dir, e := storageDir()
	if e != nil {
		return nil, e
	}
	file := filepath.Join(dir, "recent.json")
	list := []recentProject{}
	b, e := os.ReadFile(file)
	if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	if e == nil && json.Unmarshal(b, &list) != nil {
		return nil, errors.New("최근 프로젝트 목록 오류")
	}
	if action == "" {
		return list, nil
	}
	star := false
	for i, x := range list {
		if x.Path == path {
			star = x.Star
			list = append(list[:i], list[i+1:]...)
			break
		}
	}
	if action == "star" {
		star = !star
	}
	if action != "forget" {
		list = append([]recentProject{{path, star}}, list...)
	}
	slices.SortStableFunc(list, func(a, b recentProject) int {
		if a.Star == b.Star {
			return 0
		}
		if a.Star {
			return -1
		}
		return 1
	})
	if len(list) > 30 {
		list = list[:30]
	}
	return list, writeSettings(file, list)
}

type repoView struct {
	Path, Branch, Origin, Head, Revision string
	Root, HasOrigin, Staged, Dirty       bool
	Changes, Commits, Branches           []string
	Recent                               []recentProject
}

var gitAddress = regexp.MustCompile(`^(https://[A-Za-z0-9][A-Za-z0-9.-]*(:[0-9]{1,5})?/|git@[A-Za-z0-9][A-Za-z0-9.-]*:|ssh://git@[A-Za-z0-9][A-Za-z0-9.-]*(:[0-9]{1,5})?/)[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$`)

func validAddress(s string) bool {
	return len(s) < 1024 && gitAddress.MatchString(s) && !strings.Contains(s, "..")
}
func gitRun(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "--literal-pathspecs", "-c", "core.fsmonitor=false", "-c", "credential.interactive=false", "-c", "protocol.ext.allow=never"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append((toolsInfo{}).environment(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GIT_SSH_COMMAND=ssh -o BatchMode=yes -o StrictHostKeyChecking=yes")
	cmd.WaitDelay = 2 * time.Second
	var out cappedLog
	cmd.Stdout = &out
	if e := cmd.Run(); e != nil {
		return "", errors.New("Git 작업 실패 · 저장소 상태, 인증, 브랜치와 사용자 정보를 확인하세요")
	}
	return strings.TrimRight(out.String(), "\r\n"), nil
}
func (p *project) repoInfo(ctx context.Context) (repoView, error) {
	r := repoView{Path: p.root.Name()}
	if p.single != "" {
		r.Path = filepath.Join(r.Path, p.single)
	}
	var e error
	r.Recent, e = recents("", "")
	if e != nil {
		return r, e
	}
	if p.single != "" {
		return r, nil
	}
	run := func(args ...string) string { out, _ := gitRun(ctx, r.Path, args...); return out }
	prefix, err := gitRun(ctx, r.Path, "rev-parse", "--show-prefix")
	if err != nil || prefix != "" || run("rev-parse", "--is-inside-work-tree") != "true" {
		return r, nil
	}
	r.Root = true
	r.Branch = run("branch", "--show-current")
	r.Head = run("rev-parse", "--verify", "HEAD")
	url := run("remote", "get-url", "--all", "origin")
	r.HasOrigin = slices.Contains(strings.Split(run("remote"), "\n"), "origin")
	if validAddress(url) && run("remote", "get-url", "--push", "--all", "origin") == url {
		r.Origin = url
	}
	status, e := gitRun(ctx, r.Path, "status", "--porcelain=v1", "--no-renames", "-uall", "-z")
	if e != nil || len(status) >= 64000 {
		return r, errors.New("변경 목록 확인 실패 또는 표시 한도 초과")
	}
	for _, line := range strings.Split(status, "\x00") {
		if len(line) < 4 {
			continue
		}
		r.Dirty = true
		r.Changes = append(r.Changes, line)
		if line[0] != ' ' && line[0] != '?' {
			r.Staged = true
		}
	}
	r.Branches = strings.Fields(run("branch", "--format=%(refname:short)"))
	if log := run("log", "-12", "--format=%h  %s"); log != "" {
		r.Commits = strings.Split(log, "\n")
	}
	index, e := gitRun(ctx, r.Path, "diff", "--cached", "--raw", "--no-abbrev", "--no-renames")
	if e != nil || len(index) >= 64000 {
		return r, errors.New("스테이징 상태를 확인할 수 없습니다")
	}
	r.Revision = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{r.Head, r.Branch, r.Origin, status, index}, "\x00"))))
	return r, nil
}

func (p *project) openLocal(path string, tools bool) (string, error) {
	child, e := newProject(path, false)
	if e != nil {
		return "", e
	}
	child.Tools = findTools(tools)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		child.root.Close()
		return "", e
	}
	host, key := l.Addr().String(), rand.Text()
	srv := &http.Server{ReadTimeout: 10 * time.Second, Handler: handler(child, host, key)}
	if p.links == nil {
		p.links = map[string]*sshLink{}
	}
	p.links["/local/"+host] = &sshLink{cancel: func() { srv.Close() }}
	go func() { defer child.root.Close(); defer child.closeLinks(); srv.Serve(l) }()
	return "http://" + host + "/#" + key, nil
}
func (p *project) repository(ctx context.Context, c command) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ReadOnly || p.Remote != "" || !p.Tools.Enabled || p.Busy || c.Version != p.Version || len(p.Review) > 0 || len(p.Plan) > p.Step {
		return nil, errors.New("로컬 -tools 세션에서 검토와 계획을 마치고 시작하세요")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if c.Choice == "info" {
		return p.repoInfo(ctx)
	}
	if !c.Confirmed {
		return nil, errors.New("사용자 확인이 필요합니다")
	}
	if c.Choice == "star" || c.Choice == "forget" {
		return recents(c.Choice, c.Path)
	}
	if c.Choice == "open" || c.Choice == "clone" {
		if !filepath.IsAbs(c.Path) || filepath.Clean(c.Path) != c.Path {
			return nil, errors.New("절대 경로를 입력하세요")
		}
		if c.Choice == "clone" {
			if !validAddress(c.Text) {
				return nil, errors.New("인증 정보 없는 HTTPS 또는 Git SSH 주소를 입력하세요")
			}
			if _, e := os.Lstat(c.Path); !os.IsNotExist(e) {
				return nil, errors.New("새 폴더 경로를 입력하세요")
			}
			if _, e := gitRun(ctx, filepath.Dir(c.Path), "clone", "--no-recurse-submodules", "--", c.Text, c.Path); e != nil {
				return nil, e
			}
		}
		url, e := p.openLocal(c.Path, c.Override)
		if e != nil {
			return nil, e
		}
		_, _ = recents("open", c.Path)
		return map[string]string{"URL": url}, nil
	}
	if p.terminals > 0 {
		return nil, errors.New("터미널을 먼저 종료하세요")
	}
	r, e := p.repoInfo(ctx)
	if e != nil {
		return nil, e
	}
	if c.Choice == "init" {
		if p.single != "" || r.Root || p.access != nil {
			return nil, errors.New("로컬의 새 폴더에서만 Git 초기화가 가능합니다")
		}
		if _, e := p.root.Lstat(".git"); !os.IsNotExist(e) {
			return nil, errors.New("기존 Git 설정을 확인하세요")
		}
		if _, e := gitRun(ctx, r.Path, "rev-parse", "--git-dir"); e == nil {
			return nil, errors.New("상위 Git 저장소의 최상위 폴더를 열어 주세요")
		}
		if _, e := gitRun(ctx, r.Path, "init", "-b", "main"); e != nil {
			return nil, e
		}
		p.Version++
		return p.repoInfo(ctx)
	}
	if !r.Root || r.Revision != c.Lang {
		return nil, errors.New("저장소 루트와 변경 상태를 다시 확인하세요")
	}
	var args []string
	switch c.Choice {
	case "origin":
		if r.HasOrigin || !validAddress(c.Text) {
			return nil, errors.New("origin과 Git 주소를 확인하세요")
		}
		args = []string{"remote", "add", "origin", c.Text}
	case "stage":
		if !p.allowed[c.Path] || !slices.ContainsFunc(r.Changes, func(line string) bool { return line[3:] == c.Path }) {
			return nil, errors.New("변경된 프로젝트 파일을 선택하세요")
		}
		args = []string{"add", "--", c.Path}
	case "unstage":
		if !filepath.IsLocal(c.Path) || !slices.ContainsFunc(r.Changes, func(line string) bool { return line[3:] == c.Path }) {
			return nil, errors.New("파일 선택 오류")
		}
		args = []string{"reset", "--", c.Path}
	case "commit":
		if !r.Staged || strings.TrimSpace(c.Text) == "" || len(c.Text) > 2048 {
			return nil, errors.New("스테이징 후 커밋 메시지를 입력하세요")
		}
		args = []string{"commit", "-m", c.Text}
	case "fetch", "pull", "push":
		if r.Origin == "" || r.Origin != c.Text || r.Branch == "" {
			return nil, errors.New("origin 주소와 현재 브랜치를 확인하세요")
		}
		ref := "refs/heads/" + r.Branch
		switch c.Choice {
		case "fetch":
			args = []string{"fetch", "--no-recurse-submodules", "origin"}
		case "pull":
			if r.Dirty {
				return nil, errors.New("변경을 정리한 뒤 pull 하세요")
			}
			args = []string{"pull", "--ff-only", "--no-rebase", "--no-recurse-submodules", "origin", ref}
		case "push":
			if r.Head == "" {
				return nil, errors.New("커밋이 없습니다")
			}
			args = []string{"push", "--no-follow-tags", "--recurse-submodules=no", "origin", r.Head + ":" + ref}
		}
	default:
		return nil, errors.New("지원하지 않는 Git 동작")
	}
	if _, e = gitRun(ctx, r.Path, args...); e != nil {
		return nil, e
	}
	p.Version++
	if e = p.scan(); e != nil {
		return nil, e
	}
	return true, nil
}
