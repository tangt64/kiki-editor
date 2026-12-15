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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type account struct {
	Hash     string
	Projects map[string]assignment
}
type assignment struct {
	Root, Resource, Workspace string
	Allow                     []lab.Action
}
type sharedConfig struct {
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
	portal   *portalSession
	auditDir string
	ctx      context.Context
	cancel   context.CancelFunc
	grant    lab.Grant
	project  *project
	serve    http.Handler
	version  [32]byte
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
	case "labPreview":
		return s.portal != nil && s.allowed(lab.Preview)
	case "state", "read", "inspect", "stop":
		return s.allowed(lab.Read)
	case "edit", "restore", "decide", "final", "reject", "back", "abandon", "format", "settings", "journal":
		return s.allowed(lab.Propose)
	case "ask", "rewrite", "next", "criteria", "audit":
		return s.allowed(lab.Propose, lab.SendToModel)
	case "approve":
		return s.allowed(lab.Propose, lab.Approve)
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
	host, file string
	mu         sync.Mutex
	sessions   map[string]*accessSession
	slots      chan struct{}
	workers    sync.WaitGroup
}

func newGateway(host, file string) *gateway {
	return &gateway{host: host, file: file, sessions: map[string]*accessSession{}, slots: make(chan struct{}, 2)}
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

func serveShared(file string, desktop, console bool) {
	path, e := filepath.Abs(file)
	if e != nil {
		log.Fatal(e)
	}
	l, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *listenPort))
	if e != nil {
		log.Fatal(e)
	}
	host := l.Addr().String()
	g := newGateway(host, path)
	if _, _, e = g.config(); e != nil {
		log.Fatal("공유 서버 설정을 확인하세요")
	}
	fmt.Printf("http://%s/\n", host)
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
	var in struct{ User, Password, Project string }
	deny := func() { http.Error(w, "로그인 정보와 프로젝트 권한을 확인하세요", 401) }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in) != nil {
		deny()
		return
	}
	cfg, version, e := g.config()
	a, exists := cfg.Accounts[in.User]
	salt, _, ok := strings.Cut(a.Hash, ".")
	key := passwordKey(in.Password, salt)
	assigned, found := a.Projects[in.Project]
	if e != nil || subtle.ConstantTimeCompare([]byte(key), []byte(a.Hash)) != 1 || !ok || len(salt) < 20 || !exists || !found || !filepath.IsAbs(assigned.Root) {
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
	for _, a := range assigned.Allow {
		switch a {
		case lab.Read, lab.Propose, lab.Approve, lab.SendToModel:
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
	s := &accessSession{ctx: ctx, cancel: cancel, grant: grant, version: version}
	private := filepath.Join(home, ".kiki-private", fmt.Sprintf("%x", sha256.Sum256([]byte(in.User))))
	p, e := openProject(root, false, &project{access: s, private: private})
	if e != nil {
		cancel()
		deny()
		return
	}
	p.ReadOnly = !s.allowed(lab.Propose)
	p.Tools = toolsInfo{Programs: map[string]string{}}
	s.project = p
	sessionKey := rand.Text()
	s.serve = handler(p, g.host, sessionKey)
	// The browser's login token never authenticates directly against a worker.
	original := s.serve
	s.serve = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Kiki", sessionKey)
		original.ServeHTTP(w, r)
	})
	json.NewEncoder(w).Encode(map[string]any{"Key": g.register(s), "Scope": grant.Scope, "Expires": grant.ExpiresAt, "Permissions": grant.Permissions})
}
func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	if r.Host != g.host {
		http.Error(w, "host", 403)
		return
	}
	if r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/kiki.js" || r.URL.Path == "/kiki.css") {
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
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+g.host {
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
