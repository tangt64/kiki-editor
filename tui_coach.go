package main

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"strings"
)

func (m *consoleUI) hintRows() []string {
	p := m.p
	d := p.Review[m.reviewFile]
	b := d.Blocks[m.block]
	h := p.ReviewHints[b.ID]
	rows := []string{fmt.Sprintf("%s · %d행 · 블록 %d · 힌트 %d/3", d.Path, b.At+1, b.ID+1, h.Level), ""}
	add := func(s string) {
		rows = append(rows, strings.Split(ansi.Hardwrap(safeText(s), max(8, m.width-5), true), "\n")...)
	}
	if h.Level == 0 {
		add("F2를 누르면 선택 블록의 변경 전후 코드와 언어를 모델에 보냅니다.")
		if failed := p.failingTest(); failed != "" {
			add("함께 보낼 실패 테스트 이름 · " + failed)
		}
	} else {
		if h.Earlier {
			add("직접 수정 전 힌트 · 새 후보를 다시 검사하세요.")
		}
		if h.Test != "" {
			add("힌트 요청 당시 · " + h.Test)
		}
		for i, q := range h.Questions {
			add(fmt.Sprintf("%d. %s", i+1, q))
		}
		if h.Level < 3 {
			add("다음 힌트는 추가 전송 없이 열립니다.")
		}
	}
	rows = append(rows, "")
	for _, s := range b.Old {
		add("− " + strings.TrimRight(s, "\r\n"))
	}
	for _, s := range b.New {
		add("+ " + strings.TrimRight(s, "\r\n"))
	}
	return rows
}
func (m *consoleUI) coachKey(key tea.KeyMsg) tea.Cmd {
	if key.Paste {
		return nil
	}
	p := m.p
	d := p.Review[m.reviewFile]
	b := d.Blocks[m.block]
	switch key.Type {
	case tea.KeyEsc:
		m.panel = ""
	case tea.KeyUp:
		m.pick = max(0, m.pick-1)
	case tea.KeyDown:
		m.pick = min(len(m.hintRows())-1, m.pick+1)
	case tea.KeyF2:
		if b.Decision == "exclude" {
			m.note = "제외한 블록입니다"
			return nil
		}
		if p.ReviewHints[b.ID].Level == 3 {
			m.note = "힌트 세 단계를 모두 열었습니다"
			return nil
		}
		m.panel = ""
		return m.start("hint")
	case tea.KeyF3:
		text, err := d.selected()
		if err != nil {
			m.note = err.Error()
			return nil
		}
		text = strings.ReplaceAll(text, "\r\n", "\n")
		cmd := m.edit("revise", text)
		if m.input.Value() != text {
			m.mode = ""
			m.note = "원문을 안전하게 표시할 수 없습니다. WEB에서 수정하세요."
			return nil
		}
		m.panel = ""
		m.note = "F2 새 후보 검토 · 원본 미저장"
		return cmd
	case tea.KeyF6:
		if p.PythonSuite && strings.HasSuffix(d.Path, ".py") {
			m.panel = ""
			return m.edit("pythonSuite", m.suitePaths())
		}
		if !p.Tools.Enabled {
			m.note = "격리 검사는 -tools가 필요합니다"
			return nil
		}
		env := ""
		if p.Execution != nil {
			env = p.Execution.Environment
		}
		m.panel = ""
		return m.edit("verify", env)
	}
	return nil
}
func (m *consoleUI) submitRevision() {
	p := m.p
	path := p.Review[m.reviewFile].Path
	if e := p.act(command{Action: "revise", Path: path, Choice: p.Candidate, Version: p.Version, Text: m.input.Value()}); e != nil {
		m.note = e.Error()
		return
	}
	m.mode = ""
	m.block, m.reviewFile, m.offset = 0, 0, 0
	for i, d := range p.Review {
		if d.Path == path {
			m.reviewFile = i
		}
	}
	m.compare = false
	m.direct = false
	m.note = "수정 후보 · F1 → F4 → F6 격리 검사 · F7 재검토 · 원본 미저장"
}
