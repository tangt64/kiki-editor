package main

import (
	"bytes"
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"kiki-editor/internal/lab"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type account struct {
	Disabled, Run bool
	Until         time.Time
	Hash          string
	Projects      map[string]assignment
}
type assignment struct {
	Root, Resource, Workspace string
	Allow                     []lab.Action
	PythonSuite               bool   `json:",omitempty"`
	PytestProfile             string `json:",omitempty"`
}
type sharedConfig struct {
	Beta     bool
	Labs     []binding
	Minutes  int
	Accounts map[string]account
}

func passwordKey(password, salt string) string {
	key, _ := pbkdf2.Key(sha256.New, password, []byte(salt), 600000, 32)
	return salt + "." + hex.EncodeToString(key)
}
func printHash() {
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 1025))
	password := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if e != nil || len(password) < 12 || len(b) > 1024 {
		log.Fatal("표준 입력으로 12~1022바이트 암호를 전달하세요")
	}
	fmt.Println(passwordKey(password, rand.Text()))
}

type accessSession struct {
	trial         *trialAccount
	previewRun    bool
	pythonSuite   bool
	pytestProfile string
	currentGrant  func() bool
	portal        *portalSession
	auditDir      string
	ctx           context.Context
	cancel        context.CancelFunc
	grant         lab.Grant
	project       *project
	serve         http.Handler
	version       [32]byte
}

func (s *accessSession) allowed(actions ...lab.Action) bool {
	if s.ctx.Err() != nil {
		return false
	}
	for _, a := range actions {
		if s.grant.Check(s.grant.Scope, a, time.Now()) != nil {
			return false
		}
	}
	return true
}
func (s *accessSession) permit(c command) bool {
	if s.portal != nil && !s.portal.active.Load() && c.Action != "state" && c.Action != "inspect" && c.Action != "read" {
		return false
	}
	switch c.Action {
	case "storage":
		return s.portal == nil && s.project != nil && s.project.Beta && s.allowed(lab.Propose) && (c.Choice == "list" || s.allowed(lab.Approve))
	case "play":
		return s.previewRun && s.portal == nil && s.allowed(lab.Propose)
	case "labPreview":
		return s.portal != nil && s.allowed(lab.Preview)
	case "state", "read", "inspect", "impact", "stop":
		return s.allowed(lab.Read)
	case "designSave", "designList", "designOpen", "designDelete":
		return s.portal == nil && s.allowed(lab.Propose)
	case "edit", "revise", "restore", "decide", "final", "reject", "back", "abandon", "format", "settings", "journal":
		return s.allowed(lab.Propose)
	case "codeHistory":
		return s.portal == nil && s.project != nil && s.allowed(lab.Read, lab.Propose) && (c.Choice != "ask" || s.allowed(lab.SendToModel))
	case "coach", "ask", "rewrite", "next", "criteria", "audit":
		return s.allowed(lab.Propose, lab.SendToModel)
	case "approve":
		return s.allowed(lab.Propose, lab.Approve)
	case "pythonSuite", "pythonScope", "pythonCollect":
		return s.portal == nil && s.trial == nil && s.pythonSuite && s.allowed(lab.Read, lab.Propose, lab.Verify)
	case "pythonSuggest", "pythonCheck":
		return s.portal == nil && s.project != nil && s.project.PythonCheck && s.allowed(lab.Read, lab.Propose, lab.Verify)
	case "verify":
		return s.allowed(lab.Verify)
	case "build", "run", "checktest", "lsp":
		return s.allowed(lab.Execute)
	case "terminalAI":
		return s.allowed(lab.Terminal, lab.SendToModel)
	default:
		return false
	}
}

type gateway struct {
	dashboard          adminBoard
	trials             trialPool
	host, file, origin string
	mu                 sync.Mutex
	sessions           map[string]*accessSession
	slots              chan struct{}
	workers            sync.WaitGroup
}

func newGateway(host, file string) *gateway {
	return &gateway{host: host, origin: "http://" + host, file: file, sessions: map[string]*accessSession{}, slots: make(chan struct{}, 2)}
}
func (g *gateway) config() (sharedConfig, [32]byte, error) {
	var cfg sharedConfig
	raw, e := os.ReadFile(g.file)
	if e == nil {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		e = d.Decode(&cfg)
		if d.Decode(new(any)) != io.EOF {
			e = errors.New("config")
		}
	}
	if cfg.Minutes < 1 || cfg.Minutes > 1440 || len(cfg.Accounts)+len(cfg.Labs) == 0 {
		e = errors.New("accounts")
	}
	return cfg, sha256.Sum256(raw), e
}

// Container publishing changes the transport address, never the trusted origin.
func containerHost(origin string) (string, error) {
	u, e := url.Parse(origin)
	if e != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(u.Host, "*%") || origin != u.Scheme+"://"+u.Host ||
		!(u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "127.0.0.1") {
		return "", errors.New("KIKI_CONTAINER_ORIGIN에는 HTTPS 주소 또는 http://127.0.0.1:포트를 지정하세요")
	}
	return u.Host, nil
}
func serveShared(file string, desktop, console bool) {
	path, e := filepath.Abs(file)
	if e != nil {
		log.Fatal(e)
	}
	addr := "127.0.0.1"
	origin := os.Getenv("KIKI_CONTAINER_ORIGIN")
	var external string
	if origin != "" {
		if desktop || console || *listenPort <= 0 {
			log.Fatal("컨테이너 모드는 공유 웹 서버와 고정 포트가 필요합니다")
		}
		external, e = containerHost(origin)
		if e != nil {
			log.Fatal(e)
		}
		addr = "0.0.0.0"
	}
	var l net.Listener
	if socket := os.Getenv("KIKI_EDITOR_SOCKET"); socket != "" {
		if external != "editor.dustbox.kr" || socket != "/run/kiki/editor.sock" {
			log.Fatal("잘못된 에디터 소켓 설정")
		}
		l, e = net.Listen("unix", socket)
		if e == nil {
			e = os.Chmod(socket, 0600)
		}
	} else {
		l, e = net.Listen("tcp4", fmt.Sprintf("%s:%d", addr, *listenPort))
	}
	if e != nil {
		log.Fatal(e)
	}
	host := l.Addr().String()
	g := newGateway(host, path)
	if external != "" {
		g.host = external
		g.origin = origin
	}
	if _, _, e = g.config(); e != nil {
		log.Fatal("공유 서버 설정을 확인하세요")
	}
	fmt.Printf("%s/\n", g.origin)
	srv := http.Server{Handler: g, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	if desktop || console {
		go srv.Serve(l)
		defer func() {
			srv.Close()
			g.mu.Lock()
			for _, s := range g.sessions {
				s.cancel()
			}
			g.mu.Unlock()
			g.workers.Wait()
		}()
		root := "http://" + host + "/"
		if console {
			e = labConsole(root, os.Stdin, os.Stdout)
		} else {
			e = desktopWindow(root)
		}
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
		return
	}
	if e = srv.Serve(l); e != nil && e != http.ErrServerClosed {
		log.Fatal(e)
	}
}
func (g *gateway) current(s *accessSession) bool {
	_, finger, e := g.config()
	return e == nil && finger == s.version && s.allowed(lab.Read) && s.revalidate()
}
func (g *gateway) register(s *accessSession) string {
	key := rand.Text()
	g.mu.Lock()
	g.sessions[key] = s
	g.mu.Unlock()
	g.workers.Add(1)
	go func() {
		defer g.workers.Done()
		defer func() {
			g.mu.Lock()
			delete(g.sessions, key)
			g.mu.Unlock()
			if s.portal != nil {
				s.portal.provider.Disconnect(context.Background(), s.grant.Scope)
			}
			if p := s.project; p != nil {
				p.closeLinks()
				p.root.Close()
			}
			if s.trial != nil {
				g.trials.release(s.trial)
			}
		}()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-ticker.C:
				if !g.current(s) {
					s.cancel()
					return
				}
			}
		}
	}()
	return key
}
func (g *gateway) login(w http.ResponseWriter, r *http.Request) {
	select {
	case g.slots <- struct{}{}:
		defer func() { <-g.slots }()
	default:
		http.Error(w, "busy", 429)
		return
	}
	var in struct {
		User, Password, Project string
		IssueTrial              bool
	}
	deny := func() { http.Error(w, "로그인 정보와 프로젝트 권한을 확인하세요", 401) }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in) != nil {
		deny()
		return
	}
	cfg, version, e := g.config()
	if in.IssueTrial {
		if e != nil || !cfg.Beta || !g.trials.enabled() || r.Header.Get("Origin") != g.origin || r.Header.Get("X-Kiki") != "login" {
			http.Error(w, "발급 불가", 403)
			return
		}
		g.trials.issue(w, cfg)
		return
	}
	a, exists := cfg.Accounts[in.User]
	var trial *trialAccount
	if e == nil && cfg.Beta && !exists {
		trial = g.trials.lookup(in.User)
		if trial != nil {
			a, exists = trial.account, true
		}
	}
	salt, _, ok := strings.Cut(a.Hash, ".")
	key := passwordKey(in.Password, salt)
	assigned, found := a.Projects[in.Project]
	if e != nil || subtle.ConstantTimeCompare([]byte(key), []byte(a.Hash)) != 1 || !ok || len(salt) < 20 || a.Disabled || (cfg.Beta && !time.Now().Before(a.Until)) || !exists || !found || !filepath.IsAbs(assigned.Root) {
		deny()
		return
	}
	root, e := filepath.EvalSymlinks(assigned.Root)
	if e != nil {
		deny()
		return
	}
	home, e := filepath.EvalSymlinks(filepath.Dir(g.file))
	if e != nil {
		deny()
		return
	}
	// Never expose the account file or the private settings tree through a workspace.
	rel, err := filepath.Rel(root, home)
	privateRel, privateErr := filepath.Rel(filepath.Join(home, ".kiki-private"), root)
	if (err == nil && filepath.IsLocal(rel)) || (privateErr == nil && filepath.IsLocal(privateRel)) || filepath.Clean(root) == filepath.Clean(g.file) {
		deny()
		return
	}
	grant := lab.Grant{Scope: lab.Scope{Provider: "shared", User: in.User, Project: in.Project, Resource: assigned.Resource, Workspace: assigned.Workspace}, ExpiresAt: time.Now().Add(time.Duration(cfg.Minutes) * time.Minute), Permissions: map[lab.Action]bool{}}
	if cfg.Beta && grant.ExpiresAt.After(a.Until) {
		grant.ExpiresAt = a.Until
	}
	for _, a := range assigned.Allow {
		switch a {
		case lab.Read, lab.Propose, lab.Approve, lab.SendToModel, lab.Verify:
			grant.Permissions[a] = true
		default:
			deny()
			return
		}
	}
	if grant.Check(grant.Scope, lab.Read, time.Now()) != nil {
		deny()
		return
	}
	ctx, cancel := context.WithDeadline(context.Background(), grant.ExpiresAt)
	s := &accessSession{ctx: ctx, cancel: cancel, grant: grant, version: version, pythonSuite: assigned.PythonSuite && trial == nil, pytestProfile: assigned.PytestProfile}
	s.currentGrant = func() bool { return g.current(s) }
	private := filepath.Join(home, ".kiki-private", fmt.Sprintf("%x", sha256.Sum256([]byte(in.User))))
	if trial != nil {
		if !g.trials.acquire(trial) {
			cancel()
			http.Error(w, "busy", 429)
			return
		}
		private = filepath.Join(trial.dir, "private")
	}
	p, e := openProject(root, false, &project{access: s, private: private})
	if e != nil {
		if trial != nil {
			g.trials.release(trial)
		}
		cancel()
		deny()
		return
	}
	p.ReadOnly = !s.allowed(lab.Propose)
	p.Tools = toolsInfo{Programs: map[string]string{}}
	if cfg.Beta {
		p.Beta = true
		p.StorageLimit = quotaBytes()
		if trial != nil {
			p.StorageLimit = min(p.StorageLimit, 4<<20)
			s.trial = trial
		}
		s.previewRun = a.Run && s.allowed(lab.Propose) && os.Getenv("KIKI_BETA_IMAGE") != ""
		p.PreviewRun = s.previewRun
	}
	p.PythonCheck = os.Getenv("KIKI_PYTHON_QUEUE") != "" && s.allowed(lab.Read, lab.Propose, lab.Verify)
	s.project = p
	p.PythonSuite = p.suiteEnabled()
	p.SharedPythonSuite = p.PythonSuite
	sessionKey := rand.Text()
	s.serve = handler(p, g.host, sessionKey)
	// The browser's login token never authenticates directly against a worker.
	original := s.serve
	s.serve = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Kiki", sessionKey)
		original.ServeHTTP(w, r)
	})
	json.NewEncoder(w).Encode(map[string]any{"Key": g.register(s), "Scope": grant.Scope, "Expires": grant.ExpiresAt, "Permissions": grant.Permissions, "Trial": trial != nil})
}
func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	if r.Host != g.host {
		http.Error(w, "host", 403)
		return
	}
	if isFavicon(r) || r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/kiki.js" || r.URL.Path == "/kiki.css") {
		if r.URL.Path == "/" {
			if cfg, _, e := g.config(); e == nil && cfg.Beta {
				w.Header().Set("X-Kiki-Beta", "1")
				if g.trials.enabled() {
					w.Header().Set("X-Kiki-Trial", "1")
				}
			}
		}
		handler(nil, g.host, "").ServeHTTP(w, r)
		return
	}
	if r.URL.Path == "/terminal" && r.Method == "GET" {
		g.portalTerminal(w, r)
		return
	}
	if r.Method != "POST" || r.Header.Get("X-Kiki") == "" {
		http.Error(w, "denied", 403)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != g.origin {
		http.Error(w, "origin", 403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/lab/exchange" {
		g.exchange(w, r)
		return
	}
	if r.URL.Path == "/login" {
		g.login(w, r)
		return
	}
	if r.URL.Path == "/api" && strings.HasPrefix(r.Header.Get("X-Kiki"), "admin:") {
		g.adminAPI(w, r)
		return
	}
	g.mu.Lock()
	s := g.sessions[r.Header.Get("X-Kiki")]
	g.mu.Unlock()
	if s == nil || !g.current(s) {
		if s != nil {
			s.cancel()
		}
		http.Error(w, "expired", 401)
		return
	}
	switch r.URL.Path {
	case "/logout":
		s.cancel()
		json.NewEncoder(w).Encode(true)
		return
	case "/lab/activate":
		if s.portal == nil {
			http.Error(w, "denied", 403)
			return
		}
		s.portal.active.Store(true)
		json.NewEncoder(w).Encode(s.info(""))
		return
	case "/identity":
		json.NewEncoder(w).Encode(s.info(""))
		return
	case "/terminal":
		http.Error(w, "denied", 403)
		return
	case "/api":
	default:
		http.NotFound(w, r)
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	var c command
	if e != nil || json.Unmarshal(raw, &c) != nil || !s.permit(c) {
		http.Error(w, "권한이 없습니다", 403)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	s.serve.ServeHTTP(w, r.WithContext(ctx))
}

func (p *project) approvalLog(outcome string) error {
	if p.access == nil {
		return nil
	}
	if e := os.MkdirAll(p.private, 0700); e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(p.private, "approvals.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	verdict := "미검토"
	if p.Audit != nil {
		verdict = "검토 완료"
		if p.Audit.Blocked {
			verdict = "문제 발견"
		}
	}
	if e = json.NewEncoder(f).Encode(map[string]any{"At": time.Now().UTC(), "Scope": p.access.grant.Scope, "Version": p.Version, "Candidate": p.Candidate, "AI": verdict, "Verification": p.Verification, "Outcome": outcome}); e != nil {
		return e
	}
	return f.Sync()
}
