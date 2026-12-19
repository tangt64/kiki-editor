package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type adminBoard struct {
	mu     sync.Mutex
	events []adminEvent
}
type adminEvent struct {
	At           time.Time
	Action, User string
}
type adminRow struct {
	User, Status string
	Trial        bool
	Until        time.Time
	Sessions     int
	Bytes, Limit int64
}

func (g *gateway) adminAuth(key string) (time.Time, bool) {
	if len(key) != 64 || !g.trials.enabled() {
		return time.Time{}, false
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(g.file), ".dashboard"))
	var unix int64
	var digest string
	if err != nil {
		return time.Time{}, false
	}
	if _, err = fmt.Sscan(string(raw), &unix, &digest); err != nil {
		return time.Time{}, false
	}
	until := time.Unix(unix, 0)
	hash := sha256.Sum256([]byte(key))
	return until, time.Now().Before(until) && subtle.ConstantTimeCompare([]byte(hex.EncodeToString(hash[:])), []byte(digest)) == 1
}

func trialUsage(dir string) int64 {
	var size int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			size += info.Size()
		}
		return nil
	})
	if err != nil {
		return -1
	}
	return size
}

func (g *gateway) adminAPI(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != g.origin {
		http.Error(w, "denied", 403)
		return
	}
	until, ok := g.adminAuth(strings.TrimPrefix(r.Header.Get("X-Kiki"), "admin:"))
	if !ok {
		http.Error(w, "denied", 403)
		return
	}
	var in struct {
		Action, User string
		Confirmed    bool
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil {
		http.Error(w, "request", 400)
		return
	}
	b := &g.dashboard
	b.mu.Lock()
	defer b.mu.Unlock()
	cfg, _, err := g.config()
	if err != nil || !cfg.Beta {
		http.Error(w, "denied", 403)
		return
	}
	if in.Action != "status" && !in.Confirmed {
		http.Error(w, "confirm", 400)
		return
	}
	pool := &g.trials
	switch in.Action {
	case "status":
	case "pause", "resume":
		pool.mu.Lock()
		pool.paused = in.Action == "pause"
		pool.mu.Unlock()
		in.User = ""
	case "disconnect", "expire":
		trial := pool.lookup(in.User)
		_, invited := cfg.Accounts[in.User]
		if trial == nil && (!invited || in.Action == "expire") {
			http.Error(w, "unknown", 404)
			return
		}
		if in.Action == "expire" {
			pool.expire(trial)
		}
		g.mu.Lock()
		for _, s := range g.sessions {
			if s.portal == nil && s.grant.Scope.User == in.User && s.trial == trial {
				s.cancel()
			}
		}
		g.mu.Unlock()
	default:
		http.Error(w, "action", 400)
		return
	}
	if in.Action != "status" {
		b.events = append([]adminEvent{{time.Now(), in.Action, in.User}}, b.events...)
		if len(b.events) > 20 {
			b.events = b.events[:20]
		}
	}
	sessions := map[string]int{}
	g.mu.Lock()
	for _, s := range g.sessions {
		if s.portal == nil && s.ctx.Err() == nil {
			sessions[s.grant.Scope.User]++
		}
	}
	g.mu.Unlock()
	rows := []adminRow{}
	pool.mu.Lock()
	paused := pool.paused
	active := []*trialAccount{}
	for _, t := range pool.accounts {
		if !t.expired {
			active = append(active, t)
		}
	}
	pool.mu.Unlock()
	for _, t := range active {
		rows = append(rows, adminRow{t.user, "활성", true, t.Until, sessions[t.user], trialUsage(t.dir), min(quotaBytes(), 4<<20)})
	}
	for name, a := range cfg.Accounts {
		status := "활성"
		if a.Disabled {
			status = "정지"
		} else if !time.Now().Before(a.Until) {
			status = "만료"
		}
		rows = append(rows, adminRow{name, status, false, a.Until, sessions[name], -1, quotaBytes()})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Trial != rows[j].Trial {
			return rows[i].Trial
		}
		return rows[i].User < rows[j].User
	})
	json.NewEncoder(w).Encode(map[string]any{"Rows": rows, "Paused": paused, "Expires": until, "Events": b.events, "Now": time.Now(), "Capacity": 8})
}
