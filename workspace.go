package main

import (
	"context"
	"errors"
	"io"
	"time"
)

type sshLink struct {
	URL    string
	Port   int
	cancel context.CancelFunc
}

func (p *project) closeLinks() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, link := range p.links {
		link.cancel()
	}
}
func (p *project) workspace(ctx context.Context, c command) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ReadOnly || p.Remote != "" || !p.Tools.Enabled || p.Busy || len(p.Review) > 0 {
		return nil, errors.New("로컬 -tools 세션에서 검토를 마친 뒤 연결하세요")
	}
	if p.links == nil {
		p.links = map[string]*sshLink{}
	}
	items, e := loadProfiles()
	if e != nil {
		return nil, e
	}
	if c.Action == "profiles" {
		links := map[string]sshLink{}
		for name, l := range p.links {
			if l.URL != "" {
				links[name] = *l
			}
		}
		return map[string]any{"Items": items, "Links": links}, nil
	}
	name := c.Choice
	if !c.Confirmed || !terminalTarget.MatchString(name) {
		return nil, errors.New("프로필 이름과 연결 확인이 필요합니다")
	}
	if c.Action == "disconnect" {
		if l := p.links[name]; l != nil {
			l.cancel()
			delete(p.links, name)
		}
		return true, nil
	}
	if c.Action == "register" {
		if p.links[name] != nil {
			return nil, errors.New("연결을 먼저 종료하세요")
		}
		return true, remote("", name, false, c.ID == 1, c.Override, false, "", 0, false, false, false, []string{c.Text, c.Path})
	}
	r, ok := items[name]
	if !ok || !r.valid() {
		return nil, errors.New("등록된 서버를 선택하세요")
	}
	if c.Action == "browse" {
		p.mu.Unlock()
		var b cappedLog
		e := connectProfile(ctx, r, name, 0, false, false, true, "", &b, nil)
		p.mu.Lock()
		return b.String(), e
	}
	if c.Action != "connect" || p.links[name] != nil {
		return nil, errors.New("연결 상태를 확인하세요")
	}
	if r.Root != c.Path || r.Alias != c.Text || r.Writable != c.Override {
		return nil, errors.New("서버 설정 변경 감지")
	}
	background, cancel := context.WithCancel(context.Background())
	link := &sshLink{cancel: cancel, Port: c.Line}
	p.links[name] = link
	ready := make(chan string, 1)
	done := make(chan struct{})
	go func() {
		defer cancel()
		connectProfile(background, r, name, c.Line, c.Lang == "tools", false, false, "", io.Discard, func(url string) error { ready <- url; return nil })
		close(done)
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.links[name] == link {
			delete(p.links, name)
		}
	}()
	p.mu.Unlock()
	var url string
	select {
	case url = <-ready:
	case <-done:
	case <-ctx.Done():
	case <-time.After(20 * time.Second):
	}
	p.mu.Lock()
	if url == "" || p.links[name] != link {
		cancel()
		return nil, errors.New("SSH 연결 실패 · 호스트 키, 인증과 원격 kiki 설치를 확인하세요")
	}
	link.URL = url
	return true, nil
}
