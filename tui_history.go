package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type terminalHistory struct {
	view                  codeHistoryView
	at, scroll            int
	level, query, confirm string
	searching             bool
}
type historyReply struct{ err error }

func (m *consoleUI) historyThread() *codeThread {
	h := &m.history
	if h.at < 0 || h.at >= len(h.view.Threads) {
		return nil
	}
	return h.view.Threads[h.at]
}
func (m *consoleUI) historyPath() string {
	if len(m.p.Review) > 0 {
		return m.p.Review[m.reviewFile].Path
	}
	return m.p.Files[m.index]
}
func (m *consoleUI) historyCommand(choice string) command {
	c := command{Action: "codeHistory", Choice: choice, Path: m.historyPath(), Version: m.p.Version, Confirmed: true, Lang: m.history.level}
	if t := m.historyThread(); t != nil {
		c.ID, c.Thread, c.ThreadRevision = t.Block, t.ID, t.Revision
	}
	return c
}
func (m *consoleUI) showHistory(prefer string) {
	if len(m.p.Files) == 0 || m.p.access != nil || !m.p.supportsCodeHistory() {
		m.note = "로컬 편집 프로젝트에서만 이력을 열 수 있습니다"
		return
	}
	c := m.historyCommand("list")
	c.Text = m.base
	data, err := m.p.codeHistory(context.Background(), c)
	if err != nil {
		m.note = err.Error()
		return
	}
	v := data.(codeHistoryView)
	h := terminalHistory{view: v, level: v.Level}
	if !validHistoryLevel(h.level) {
		h.level = "중급"
	}
	for i, t := range v.Threads {
		if t.ID == prefer || prefer == "" && len(m.p.Review) > 0 && t.Block == m.p.Review[m.reviewFile].Blocks[m.block].ID {
			h.at = i
			break
		}
	}
	m.history = h
	m.openPanel("history")
}
func (m *consoleUI) historyKey(key tea.KeyMsg) tea.Cmd {
	if key.Paste {
		return nil
	}
	h, t, k := &m.history, m.historyThread(), key.String()
	pending := len(m.p.Review) > 0
	m.note = ""
	if h.confirm != "" {
		choice := h.confirm
		h.confirm = ""
		if k != "Y" {
			return nil
		}
		_, err := m.p.codeHistory(context.Background(), m.historyCommand(choice))
		if err != nil {
			m.note = err.Error()
			return nil
		}
		prefer := ""
		if t != nil && choice != "delete" {
			prefer = t.ID
		}
		m.showHistory(prefer)
		return nil
	}
	if h.searching {
		switch k {
		case "esc", "f5", "f10":
			m.showHistory("")
		case "up", "left":
			h.at = max(0, h.at-1)
		case "down", "right":
			h.at = max(0, min(len(h.view.Threads)-1, h.at+1))
		case "f4":
			m.panel = ""
			return m.edit("history-search", h.query)
		case "enter":
			if t != nil {
				m.switchFile(t.Path)
				if m.historyPath() == t.Path {
					m.showHistory(t.ID)
				}
			}
		}
		return nil
	}
	switch k {
	case "esc", "f10":
		m.panel = ""
	case "left", "right":
		if t != nil {
			delta := 1
			if k == "left" {
				delta = -1
			}
			h.at = (h.at + delta + len(h.view.Threads)) % len(h.view.Threads)
			h.scroll = 0
		}
	case "up":
		h.scroll = max(0, h.scroll-1)
	case "down":
		h.scroll++
	case "pgup":
		h.scroll = max(0, h.scroll-max(1, m.height-8))
	case "pgdown":
		h.scroll += max(1, m.height-8)
	case "home":
		h.scroll = 0
	case "end":
		h.scroll = 1 << 28
	case "f3":
		levels := []string{"초급", "중급", "고급"}
		h.level = levels[(slices.Index(levels, h.level)+1)%len(levels)]
	case "f4":
		if !pending {
			m.panel = ""
			return m.edit("history-search", "")
		}
	case "f5":
		id := ""
		if t != nil {
			id = t.ID
		}
		m.showHistory(id)
	case "f7":
		if h.view.Enabled {
			h.confirm = "disable"
		} else {
			h.confirm = "enable"
		}
	case "f9":
		if !pending && t != nil {
			h.confirm = "delete"
		}
	case "f2", "f6":
		if t == nil {
			return nil
		}
		if !pending && !h.view.Enabled {
			m.note = "F7로 저장을 켜야 후속 문답을 기록할 수 있습니다"
			return nil
		}
		if k == "f6" {
			if m.p.Final || m.anyDirty() || len(t.Turns) == 0 || pending && len(m.p.Paths) != 1 || !pending && !t.Matches {
				m.note = "문답이 있는 단일 파일의 현재 블록에서 재작성하세요"
				return nil
			}
			m.panel = ""
			return m.edit("history-change", "")
		}
		m.panel = ""
		return m.edit("history-question", "")
	}
	return nil
}
func (m *consoleUI) submitHistory() tea.Cmd {
	text := strings.TrimSpace(m.input.Value())
	mode := m.mode
	m.mode = ""
	m.panel = "history"
	if mode == "history-search" {
		c := m.historyCommand("search")
		c.Text = text
		v, e := m.p.codeHistory(context.Background(), c)
		if e != nil {
			m.note = e.Error()
			return nil
		}
		m.history.searching = true
		m.history.view.Threads = v.([]*codeThread)
		m.history.at, m.history.query = 0, text
		return nil
	}
	if text == "" || m.historyThread() == nil {
		m.note = "질문이나 수정 요청을 입력하세요"
		return nil
	}
	m.panel = ""
	if mode == "history-change" {
		action := "ask"
		if len(m.p.Review) > 0 {
			action = "rewrite"
		}
		return m.startWithThread(action, true)
	}
	c := m.historyCommand("ask")
	c.Text = text
	p := m.p
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel, m.started, m.mode, m.lastAction = cancel, time.Now(), "busy", "history-question"
	m.preview, m.stopping, m.originView, m.elapsed = "AI 답변을 기다립니다…", false, false, 0
	return func() tea.Msg {
		_, err := p.codeHistory(ctx, c)
		if errors.Is(err, context.Canceled) {
			err = errors.New("문답을 취소했습니다")
		}
		return historyReply{err}
	}
}
func (m *consoleUI) historyLabel() string {
	switch m.mode {
	case "history-search":
		return "프로젝트 이력 검색 · 파일명, 요청, 질문, 답변"
	case "history-question":
		return "질문 · " + m.history.level + " · 변경 전후 블록 + 최근 문답 최대 3개 전송"
	case "history-change":
		if len(m.p.Review) > 0 {
			return "재작성 · 파일 전체, 최초 요청, 후보와 최근 문답 최대 3개 전송"
		}
		return "수정 제안 · 파일 전체와 최근 문답 최대 3개 전송"
	}
	return ""
}

type historyItem struct {
	when        time.Time
	label, body string
}

func (m *consoleUI) historyView() string {
	h, t := &m.history, m.historyThread()
	pending := len(m.p.Review) > 0
	status := "저장 꺼짐"
	if h.view.Enabled {
		status = "저장 켜짐"
	}
	if pending {
		status = "승인 대기 · " + status
	}
	width := max(8, m.width-4)
	height := max(1, m.height-6)
	var lines []string
	line := func(s, color string) {
		for _, l := range strings.Split(ansi.Hardwrap(safeText(s), width, true), "\n") {
			if color != "" {
				l = m.tint(l, color)
			}
			lines = append(lines, m.fit("  "+l))
		}
	}
	title := fmt.Sprintf("KIKI  /  AI 코드 이력    %s    %s", m.historyPath(), status)
	detail := "이 파일에 연결된 AI 문답이 없습니다"
	guide := "← → 블록   ↑ ↓ 스크롤   F4 검색   F5 새로고침   Esc 닫기"
	keys := "F2 질문   F3 " + h.level + "   F6 수정 제안   F7 저장 설정   F9 삭제"
	if pending {
		guide = "← → 블록   ↑ ↓ 스크롤   F5 새로고침   Esc 검토로"
		keys = "F2 질문   F3 " + h.level + "   F6 재작성   F7 저장 설정"
	}
	if h.searching {
		title = "KIKI  /  프로젝트 이력 검색"
		detail = fmt.Sprintf("%s   ·   %d건", h.query, len(h.view.Threads))
		guide = "↑ ↓ 선택   Enter 파일과 이력 열기   F4 다시 검색   Esc 돌아가기"
		keys = ""
		for i, r := range h.view.Threads {
			s := m.fit(fmt.Sprintf("  %s · %d행 · 문답 %d개   %s", r.Path, r.Line, len(r.Turns), strings.ReplaceAll(safeText(r.Prompt), "\n", " ")))
			if i == h.at {
				s = m.tint("›"+strings.TrimPrefix(s, " "), terminalGold)
			}
			lines = append(lines, s)
		}
		h.scroll = max(0, h.at-height+1)
	} else if t != nil {
		pos := fmt.Sprintf("승인 당시 %d행", t.Line)
		if pending {
			pos = fmt.Sprintf("블록 %d", t.Block+1)
		} else if t.Matches {
			pos = fmt.Sprintf("현재 %d행", t.CurrentLine)
		}
		if t.Imported {
			pos += " · 가져온 기록"
		}
		detail = fmt.Sprintf("%d/%d   %s   ·   문답 %d개   ·   %s %s", h.at+1, len(h.view.Threads), pos, len(t.Turns), t.Client, t.Model)
		line("요청  "+t.Prompt, terminalGold)
		if t.Feedback != "" {
			line("수정  "+t.Feedback, terminalGold)
		}
		for _, s := range []struct{ value, sign, color string }{{t.Before, "− ", "#FF999B"}, {t.After, "+ ", "#86DBB3"}} {
			if s.value != "" {
				for _, v := range strings.Split(strings.TrimSuffix(s.value, "\n"), "\n") {
					line(s.sign+v, s.color)
				}
			}
		}
		var items []historyItem
		for _, e := range t.Events {
			items = append(items, historyItem{e.At, e.Label, ""})
		}
		if !t.SavedAt.IsZero() {
			label := "승인 저장"
			if t.Imported {
				label = "백업의 저장 시각"
			}
			items = append(items, historyItem{t.SavedAt, label, ""})
		}
		for _, q := range t.Turns {
			items = append(items, historyItem{q.At, q.Client + " · " + q.Level + "   " + q.Question, q.Answer})
		}
		slices.SortStableFunc(items, func(a, b historyItem) int { return a.when.Compare(b.when) })
		for _, item := range items {
			c := "#9CA3AF"
			if item.body != "" {
				c = terminalGold
			}
			line(item.when.Local().Format("01/02 15:04")+"   "+item.label, c)
			if item.body != "" {
				line("  ↳ "+item.body, "")
				line("", "")
			}
		}
	} else {
		line("F7 이력 저장 설정 · 코드 검토 중에도 질문할 수 있습니다.", "")
	}
	if h.confirm != "" {
		guide = map[string]string{"enable": "승인 코드와 문답을 개인 설정에 평문 저장할까요?", "disable": "기존 문답은 유지하고 저장을 끌까요?", "delete": "이 블록의 문답을 모두 삭제할까요?"}[h.confirm]
		keys = "Y 확인    Esc 취소"
	}
	h.scroll = min(h.scroll, max(0, len(lines)-height))
	fit := func(s string) string { return m.fit(strings.ReplaceAll(safeText(s), "\n", " ")) }
	result := []string{m.tint(fit(title), terminalGold), fit(detail), ""}
	for i := 0; i < height; i++ {
		s := ""
		if j := i + h.scroll; j < len(lines) {
			s = lines[j]
		}
		result = append(result, s)
	}
	note := m.note
	if note == "" && len(lines) > height {
		note = fmt.Sprintf("%d–%d / %d   PgUp · PgDn", h.scroll+1, h.scroll+height, len(lines))
	}
	return strings.Join(append(result, fit(note), fit(guide), m.tint(fit(keys), terminalGold)), "\n")
}
