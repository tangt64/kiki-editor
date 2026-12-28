package main

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type tuiTab struct {
	base string
	pad  *terminalBuffer
}

func (m *consoleUI) anyDirty() bool {
	if m.dirty() {
		return true
	}
	for _, tab := range m.tabs {
		if tab.pad.text != tab.pad.original {
			return true
		}
	}
	return false
}
func (m *consoleUI) switchFile(name string) {
	i := slices.Index(m.p.Files, name)
	if i < 0 {
		return
	}
	if m.p.single != "" && m.dirty() {
		m.note = "초안을 먼저 검토하세요"
		return
	}
	if m.tabs == nil {
		m.tabs = map[string]tuiTab{}
	}
	if len(m.p.Files) > 0 {
		m.tabs[m.p.Files[m.index]] = tuiTab{m.base, m.pad}
	}
	if tab, ok := m.tabs[name]; ok {
		m.index = i
		m.base = tab.base
		m.pad = tab.pad
	} else {
		text, err := m.p.read(name)
		if err != nil {
			m.note = err.Error()
			return
		}
		m.index = i
		m.base = text
		m.pad = newBuffer(text)
	}
	delete(m.tabs, name)
	m.scope = nil
	m.query = ""
	m.retryAction = ""
	m.requirements = ""
	m.panel = ""
	m.note = ""
}
func (m *consoleUI) refreshSavedTabs() {
	for name, text := range m.p.Saved {
		if _, ok := m.tabs[name]; ok {
			m.tabs[name] = tuiTab{text, newBuffer(text)}
		}
	}
}
func (m *consoleUI) moveReview(step int) {
	files := m.p.Review
	if m.p.Final {
		m.reviewFile = (m.reviewFile + len(files) + step) % len(files)
		m.block = 0
		return
	}
	m.block += step
	if m.block >= len(files[m.reviewFile].Blocks) {
		m.reviewFile = (m.reviewFile + 1) % len(files)
		m.block = 0
	}
	if m.block < 0 {
		m.reviewFile = (m.reviewFile + len(files) - 1) % len(files)
		m.block = len(files[m.reviewFile].Blocks) - 1
	}
}
func (m *consoleUI) scopeKey(key tea.KeyMsg) {
	switch key.String() {
	case "esc", "enter", "f3":
		m.panel = ""
		return
	case "up":
		m.pick = max(0, m.pick-1)
	case "down":
		m.pick = min(len(m.p.Files)-1, m.pick+1)
	case " ":
		name := m.p.Files[m.pick]
		if m.scope[name] {
			if len(m.scope) > 1 {
				delete(m.scope, name)
			}
		} else if len(m.scope) < 16 {
			m.scope[name] = true
		}
	}
}
func (m *consoleUI) fileConfirmed() {
	p := m.p
	name := strings.TrimSpace(m.input.Value())
	mode := m.mode
	m.mode = ""
	m.panel = "files"
	if p.ReadOnly || p.Remote != "" || p.single != "" || m.anyDirty() {
		m.note = "파일 관리 전 초안을 저장하고 로컬 프로젝트를 여세요"
		return
	}
	c := command{Version: p.Version, Path: name, Confirmed: true}
	var err error
	switch mode {
	case "new-folder":
		c.Choice = "mkdir"
		_, err = p.manageFiles(c)
	case "new-file":
		c.Choice = "blank"
		var v any
		v, err = p.manageFiles(c)
		if err == nil {
			ticket := v.(fileIntake)
			c.Choice = "create"
			c.Lang = ticket.Ticket
			_, err = p.manageFiles(c)
		}
	case "rename-file":
		err = m.renameLocalFile(m.renameFrom, name)
	}
	if err != nil {
		m.note = err.Error()
		return
	}
	if err = p.scan(); err != nil {
		m.note = err.Error()
		return
	}
	m.note = "파일 목록 갱신 완료"
	m.fileFilter = ""
	if mode != "new-folder" {
		if i := slices.Index(p.Files, name); i >= 0 {
			m.index = i
			m.load()
			m.panel = ""
		}
	}
}
func (m *consoleUI) renameLocalFile(from, to string) error {
	p := m.p
	if from == to || !p.allowed[from] || !visibleName(path.Base(to)) || !p.storageDirOK(path.Dir(to)) {
		return invalidStoragePath
	}
	if _, err := p.root.Lstat(to); !os.IsNotExist(err) {
		return errors.New("같은 이름이 있습니다")
	}
	info, err := p.root.Lstat(from)
	if err != nil || !info.Mode().IsRegular() {
		return invalidStoragePath
	}
	if err = renameNewFile(p.root, from, to); err != nil {
		return err
	}
	delete(m.tabs, from)
	p.Version++
	return p.scan()
}
func (m *consoleUI) scopeLabel() string {
	if len(m.scope) == 0 {
		return m.p.Files[m.index]
	}
	names := []string{}
	for _, name := range m.p.Files {
		if m.scope[name] {
			names = append(names, name)
		}
	}
	return fmt.Sprintf("%d개 · %s (F3 범위)", len(names), strings.Join(names, ", "))
}
func (m *consoleUI) filteredFiles() []string {
	var rows []string
	for _, name := range m.p.Files {
		if strings.Contains(strings.ToLower(name), strings.ToLower(m.fileFilter)) {
			rows = append(rows, name)
		}
	}
	return rows
}
func (m *consoleUI) modelConfirmed() {
	mode := m.mode
	name := strings.TrimSpace(m.input.Value())
	m.mode = ""
	m.panel = "settings"
	if !m.modelEditable() {
		return
	}
	if mode == "model-endpoint" {
		u, err := url.Parse(name)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && (u.Scheme != "http" || !(u.Hostname() == "localhost" || net.ParseIP(u.Hostname()) != nil && net.ParseIP(u.Hostname()).IsLoopback()))) {
			m.note = "HTTPS 또는 루프백 HTTP 주소를 입력하세요"
			return
		}
		os.Setenv("KIKI_URL", name)
		os.Unsetenv("KIKI_KEY")
		m.note = "세션 주소 변경 · 필요한 경우 키를 입력하세요"
		return
	}
	if !modelName.MatchString(name) {
		m.note = "모델 이름을 확인하세요"
		return
	}
	if mode == "reviewer-name" {
		m.p.Reviewer = name
	} else {
		m.p.Model = name
	}
	m.note = "현재 세션 모델 변경 완료 · 연결 확인을 실행하세요"
}
func (m *consoleUI) modelEditable() bool {
	if len(m.p.Review) > 0 || m.p.Remote != "" || m.p.ReadOnly {
		m.note = "검토 및 관리형 작업공간에서는 변경할 수 없습니다"
		return false
	}
	return true
}
