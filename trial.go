package main

import (
	"crypto/rand"
	"encoding/json"
	"kiki-editor/internal/lab"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Trial accounts never modify the invitation file or its session fingerprint.
type trialPool struct {
	paused   bool
	mu       sync.Mutex
	accounts map[string]*trialAccount
	next     time.Time
}

type trialAccount struct {
	account
	user, dir string
	sessions  int
	expired   bool
}

func (p *trialPool) enabled() bool {
	return filepath.IsAbs(os.Getenv("KIKI_TRIAL_DIR"))
}

func (p *trialPool) issue(w http.ResponseWriter, cfg sharedConfig) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.paused {
		http.Error(w, "임시 발급 중지", 503)
		return
	}
	if len(p.accounts) >= 8 || time.Now().Before(p.next) {
		http.Error(w, "발급 한도", 429)
		return
	}
	p.next = time.Now().Add(10 * time.Second)
	name := "trial-" + rand.Text()[:12]
	_, reserved := cfg.Accounts[name]
	if reserved || p.accounts[name] != nil {
		http.Error(w, "발급 불가", 503)
		return
	}
	dir, err := os.MkdirTemp(os.Getenv("KIKI_TRIAL_DIR"), "kiki-trial-")
	if err != nil {
		http.Error(w, "저장 공간 오류", 503)
		return
	}
	root := filepath.Join(dir, "demo")
	if starter(root) != nil {
		os.RemoveAll(dir)
		http.Error(w, "예제 준비 오류", 503)
		return
	}
	password, id := rand.Text(), rand.Text()
	t := &trialAccount{user: name, dir: dir, account: account{
		Hash:     passwordKey(password, rand.Text()),
		Until:    time.Now().Add(time.Hour),
		Projects: map[string]assignment{"demo": {Root: root, Resource: id, Workspace: id, Allow: []lab.Action{lab.Read, lab.Propose, lab.Approve}}},
	}}
	if p.accounts == nil {
		p.accounts = make(map[string]*trialAccount)
	}
	p.accounts[name] = t
	time.AfterFunc(time.Until(t.Until), func() { p.expire(t) })
	json.NewEncoder(w).Encode(map[string]any{"User": name, "Password": password, "Until": t.Until})
}

func (p *trialPool) lookup(user string) *trialAccount {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.accounts[user]
	if t == nil || t.expired || !time.Now().Before(t.Until) {
		return nil
	}
	return t
}

func (p *trialPool) acquire(t *trialAccount) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t.expired || !time.Now().Before(t.Until) || t.sessions >= 2 {
		return false
	}
	t.sessions++
	return true
}

func (p *trialPool) release(t *trialAccount) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t.sessions--
	p.cleanup(t)
}

func (p *trialPool) expire(t *trialAccount) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t.expired = true
	p.cleanup(t)
}

func (p *trialPool) cleanup(t *trialAccount) {
	if t.expired && t.sessions == 0 && p.accounts[t.user] == t {
		if os.RemoveAll(t.dir) != nil {
			time.AfterFunc(time.Minute, func() { p.expire(t) })
			return
		}
		delete(p.accounts, t.user)
	}
}
