package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/gorilla/websocket"
	"kiki-editor/internal/lab"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

type binding struct {
	Scope       lab.Scope
	Alias, Root string
	Allow       []lab.Action
	PreviewPort int
}
type portalSession struct {
	provider lab.Provider
	target   binding
	upstream *url.URL
	active   atomic.Bool
}

func (s *accessSession) revalidate() bool {
	if s.portal == nil {
		return true
	}
	fresh, e := s.portal.provider.Refresh(s.ctx, s.grant.Scope)
	if e != nil || fresh.ExpiresAt.Before(s.grant.ExpiresAt) || fresh.Check(s.grant.Scope, lab.Read, time.Now()) != nil {
		return false
	}
	for a, v := range s.grant.Permissions {
		if v && !fresh.Permissions[a] {
			return false
		}
	}
	return true
}
func (s *accessSession) info(key string) map[string]any {
	response := map[string]any{"Scope": s.grant.Scope, "Permissions": s.grant.Permissions, "Expires": s.grant.ExpiresAt}
	if key != "" {
		response["Key"] = key
	}
	if b := s.portal; b != nil {
		response["Lab"] = true
		response["Active"] = b.active.Load()
		response["Root"] = b.target.Root
		response["Preview"] = b.target.PreviewPort > 0 && s.allowed(lab.Preview)
	}
	return response
}
func (g *gateway) exchange(w http.ResponseWriter, r *http.Request) {
	deny := func() { http.Error(w, "터미널랩 연결을 확인하세요", 403) }
	cfg, version, e := g.config()
	var input struct{ Code string }
	if e != nil || len(cfg.Labs) == 0 || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil {
		deny()
		return
	}
	provider, e := lab.NewHTTPProvider(os.Getenv("KIKI_LAB_URL"), os.Getenv("KIKI_LAB_TOKEN"))
	if e != nil {
		deny()
		return
	}
	grant, e := provider.Exchange(r.Context(), input.Code)
	if e != nil {
		deny()
		return
	}
	handedOff := false
	defer func() {
		if !handedOff {
			provider.Disconnect(context.Background(), grant.Scope)
		}
	}()
	var target binding
	for _, t := range cfg.Labs {
		if t.Scope == grant.Scope {
			target = t
			break
		}
	}
	profile := remoteProfile{Alias: target.Alias, Root: target.Root}
	if target.Scope != grant.Scope || !profile.valid() || target.PreviewPort < 0 || target.PreviewPort > 65535 {
		deny()
		return
	}
	perms := map[lab.Action]bool{}
	for _, a := range target.Allow {
		if grant.Check(target.Scope, a, time.Now()) == nil {
			perms[a] = true
		}
	}
	grant.Permissions = perms
	if grant.Check(target.Scope, lab.Read, time.Now()) != nil {
		deny()
		return
	}
	maxExpiry := time.Now().Add(time.Duration(cfg.Minutes) * time.Minute)
	if grant.ExpiresAt.After(maxExpiry) {
		grant.ExpiresAt = maxExpiry
	}
	ctx, cancel := context.WithDeadline(context.Background(), grant.ExpiresAt)
	p := &portalSession{provider: provider, target: target}
	s := &accessSession{ctx: ctx, cancel: cancel, grant: grant, version: version, portal: p, auditDir: filepath.Join(filepath.Dir(g.file), ".kiki-private", "portal")}
	profile.Writable = s.allowed(lab.Propose)
	tools := profile.Writable && (s.allowed(lab.Execute) || s.allowed(lab.Verify))
	raw, _ := json.Marshal(target.Scope)
	name := fmt.Sprintf("lab-%x", sha256.Sum256(raw))[:28]
	if perms[lab.Preview] {
		profile.preview = target.PreviewPort
	}
	ready := make(chan string, 1)
	go func() {
		defer cancel()
		_ = connectProfile(ctx, profile, name, 0, tools, false, false, "", io.Discard, func(addr string) error { ready <- addr; return nil })
	}()
	select {
	case addr := <-ready:
		p.upstream, e = url.Parse(addr)
	case <-ctx.Done():
	case <-r.Context().Done():
	case <-time.After(20 * time.Second):
	}
	if e != nil || p.upstream == nil || p.upstream.Fragment == "" || !g.current(s) {
		cancel()
		deny()
		return
	}
	s.serve = http.HandlerFunc(s.proxyAPI)
	handedOff = true
	json.NewEncoder(w).Encode(s.info(g.register(s)))
}

func (s *accessSession) worker(ctx context.Context, data []byte) (*http.Response, error) {
	u := s.portal.upstream
	req, e := http.NewRequestWithContext(ctx, "POST", "http://"+u.Host+"/api", bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	req.Header.Set("X-Kiki", u.Fragment)
	return workerHTTP.Do(req)
}

var workerHTTP = &http.Client{Transport: &http.Transport{Proxy: nil, ResponseHeaderTimeout: 90 * time.Second, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (s *accessSession) proxyAPI(w http.ResponseWriter, r *http.Request) {
	data, e := io.ReadAll(r.Body)
	var c command
	if e != nil || json.Unmarshal(data, &c) != nil || !s.permit(c) {
		http.Error(w, "denied", 403)
		return
	}
	if (c.Action == "verify" || c.Action == "run" || c.Action == "build" || c.Action == "checktest") && strings.Contains(c.Environment, "ssh") {
		http.Error(w, "denied", 403)
		return
	}
	if c.Action == "approve" {
		// Audit the exact upstream version without persisting prompts or file data.
		resp, err := s.worker(r.Context(), []byte(`{"Action":"state"}`))
		if err != nil {
			http.Error(w, "offline", 502)
			return
		}
		var snap snapshot
		err = json.NewDecoder(resp.Body).Decode(&snap)
		resp.Body.Close()
		if err != nil || !snap.Final || snap.Version != c.Version || !s.revalidate() {
			http.Error(w, "stale", 409)
			return
		}
		if e := s.portalLog(snap, "승인 요청"); e != nil {
			http.Error(w, "audit", 500)
			return
		}
		result, err := s.worker(r.Context(), data)
		if err != nil {
			http.Error(w, "offline", 502)
			return
		}
		defer result.Body.Close()
		outcome := "저장 실패"
		if result.StatusCode == 200 {
			outcome = "승인 저장 완료"
			if c.Override {
				outcome = "예외 " + outcome
			}
		}
		if s.portalLog(snap, outcome) != nil {
			w.Header().Set("X-Kiki-Audit", "failed")
		}
		w.WriteHeader(result.StatusCode)
		io.Copy(w, result.Body)
		return
	}
	resp, e := s.worker(r.Context(), data)
	if e != nil {
		http.Error(w, "offline", 502)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	if c.Action == "state" && resp.StatusCode == 200 && !s.portal.active.Load() {
		var v snapshot
		if json.NewDecoder(resp.Body).Decode(&v) != nil {
			http.Error(w, "offline", 502)
			return
		}
		v.ReadOnly = true
		v.Tools = toolsInfo{Programs: map[string]string{}}
		json.NewEncoder(w).Encode(v)
		return
	}
	w.WriteHeader(resp.StatusCode)
	buf := make([]byte, 32768)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, e = w.Write(buf[:n]); e != nil {
				return
			}
			http.NewResponseController(w).Flush()
		}
		if err != nil {
			return
		}
	}
}
func (s *accessSession) portalLog(snap snapshot, outcome string) error {
	p := project{access: s, private: s.auditDir, snapshot: snap}
	return p.approvalLog(outcome)
}

func (g *gateway) portalTerminal(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "http://"+g.host {
		http.Error(w, "denied", 403)
		return
	}
	upgrader := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
	client, e := upgrader.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	defer client.Close()
	client.SetReadLimit(64 << 10)
	client.SetReadDeadline(time.Now().Add(6 * time.Second))
	var q terminalRequest
	if client.ReadJSON(&q) != nil {
		return
	}
	g.mu.Lock()
	s := g.sessions[q.Key]
	g.mu.Unlock()
	if s == nil || s.portal == nil || !s.portal.active.Load() || !s.allowed(lab.Terminal) || !g.current(s) || q.Target != "" {
		return
	}
	client.SetReadDeadline(time.Time{})
	host := s.portal.upstream.Host
	remote, _, e := websocket.DefaultDialer.DialContext(s.ctx, "ws://"+host+"/terminal", http.Header{"Origin": {"http://" + host}})
	if e != nil {
		return
	}
	defer remote.Close()
	stop := context.AfterFunc(s.ctx, func() { client.Close(); remote.Close() })
	defer stop()
	q.Key = s.portal.upstream.Fragment
	if remote.WriteJSON(q) != nil {
		return
	}
	copyWS := func(to, from *websocket.Conn) {
		defer to.Close()
		for {
			kind, b, e := from.ReadMessage()
			if e != nil || s.ctx.Err() != nil || to.WriteMessage(kind, b) != nil {
				return
			}
		}
	}
	go copyWS(client, remote)
	copyWS(remote, client)
}
func previewService(ctx context.Context, port int) (string, error) {
	if port < 1 || port > 65535 {
		return "", errors.New("preview disabled")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if e != nil {
		return "", e
	}
	resp, e := workerHTTP.Do(req)
	if e != nil {
		return "", errors.New("preview offline")
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	return string(b), e
}
