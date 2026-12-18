package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type designEntry struct {
	ID, Name string
	Saved    time.Time
	Text     string `json:",omitempty"`
}

var libraryLock sync.Mutex

// A named save always creates a new version. No supplied name becomes a path.
func (p *project) designs(c command) (any, error) {
	if p.root == nil || p.playOnly || p.Remote != "" || p.ReadOnly || (p.access != nil && (p.access.portal != nil || !p.access.allowed("propose"))) {
		return nil, errors.New("설계 보관 권한이 없습니다")
	}
	path, e := p.settingsPath("project")
	if e != nil {
		return nil, e
	}
	scope := p.single
	if p.access != nil {
		scope += fmt.Sprintf("%q", p.access.grant.Scope)
	}
	path = filepath.Join(filepath.Dir(path), "studio", fmt.Sprintf("%x.json", sha256.Sum256([]byte(path+"\x00"+scope))))
	libraryLock.Lock()
	defer libraryLock.Unlock()
	var entries []designEntry
	raw, e := os.ReadFile(path)
	if e == nil {
		if e = json.Unmarshal(raw, &entries); e != nil {
			return nil, errors.New("보관함을 읽을 수 없습니다")
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	switch c.Action {
	case "designSave":
		name := strings.TrimSpace(c.Path)
		var data struct {
			Schema int
			Mode   string
		}
		if name == "" || len([]rune(name)) > 60 || strings.ContainsAny(name, "\r\n\x00") || len(c.Text) > 1<<20 || json.Unmarshal([]byte(c.Text), &data) != nil || data.Schema != 1 || (data.Mode != "layout" && data.Mode != "vector" && data.Mode != "flow") {
			return nil, errors.New("설계 이름과 형식, 크기(최대 1 MiB)를 확인하세요")
		}
		if len(entries) >= 12 {
			return nil, errors.New("보관함이 가득 찼습니다. 이전 버전을 삭제하세요")
		}
		entries = append([]designEntry{{rand.Text(), name, time.Now().UTC(), c.Text}}, entries...)
	case "designOpen", "designDelete":
		found := false
		for i, d := range entries {
			if d.ID != c.Choice {
				continue
			}
			if c.Action == "designOpen" {
				return d, nil
			}
			if !c.Confirmed {
				return nil, errors.New("삭제 확인이 필요합니다")
			}
			entries = append(entries[:i], entries[i+1:]...)
			found = true
			break
		}
		if !found {
			return nil, errors.New("이미 삭제된 설계입니다")
		}
	case "designList":
	default:
		return nil, errors.New("잘못된 작업")
	}
	if c.Action != "designList" {
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return nil, e
		}
		if e = p.savePrivate(path, entries); e != nil {
			return nil, e
		}
	}
	for i := range entries {
		entries[i].Text = ""
	}
	return entries, nil
}
