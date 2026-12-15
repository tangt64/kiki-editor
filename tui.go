package main

import (
	"context"
	"fmt"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"unicode"
)

type consoleUI struct {
	p                                   *project
	width, height, index, block, offset int
	mode, note, base, preview           string
	input                               textarea.Model
	cancel                              context.CancelFunc
	events                              chan tea.Msg
}
type completed struct {
	err     error
	message string
}
type fragment string
type shellExit struct{ err error }

var syntaxWord = regexp.MustCompile(`"[^"]*"|//.*|\b(package|import|const|func|var|return|if|else|for|type|struct|switch|case|class|def|function|let|true|false|nil|null)\b|\b[0-9]+\b`)

func runTUI(path string, enabled bool) error {
	p, e := newProject(path, false)
	if e != nil {
		return e
	}
	defer p.root.Close()
	p.Tools = findTools(enabled && !p.ReadOnly)
	if len(p.Files) == 0 {
		return fmt.Errorf("편집 가능한 파일 없음")
	}
	m := &consoleUI{p: p, width: 80, height: 24}
	m.load()
	_, e = tea.NewProgram(m, tea.WithAltScreen()).Run()
	return e
}
func (m *consoleUI) load() {
	m.offset = 0
	v, e := m.p.read(m.p.Files[m.index])
	m.base = v
	if e != nil {
		m.note = e.Error()
	}
}
func (m *consoleUI) Init() tea.Cmd { return nil }
func (m *consoleUI) wait() tea.Msg { return <-m.events }
func (m *consoleUI) start(action string) tea.Cmd {
	p := m.p
	path := p.Files[m.index]
	c := command{Action: action, Version: p.Version, Text: m.input.Value(), Paths: []string{path}, Bases: map[string]string{path: m.base}, Path: path, Confirmed: true, Choice: p.Candidate}
	if action == "audit" && c.Text == "" {
		c.Text = "요구사항 충족 및 경계값 검토"
	}
	if action == "verify" {
		c.Environment = m.input.Value()
		c.Path = p.Review[0].Path
	}
	if action == "build" || action == "run" || action == "checktest" {
		c.Environment = "local"
	}
	if action == "rewrite" {
		c.Choice = "repair"
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.mode = "busy"
	m.preview = action + "…"
	m.events = make(chan tea.Msg, 32)
	emit := func(data string) error {
		select {
		case m.events <- fragment(data):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	go func() {
		var e error
		note := ""
		switch action {
		case "audit":
			_, e = p.audit(ctx, c)
		case "verify", "build", "run", "checktest":
			var res buildResult
			res, e = p.build(ctx, c, emit)
			note = res.Log
		default:
			e = p.generate(ctx, c, func(t token) error { return emit(t.Delta) })
		}
		m.events <- completed{e, note}
	}()
	return m.wait
}
func (m *consoleUI) edit(mode, value string) tea.Cmd {
	m.mode = mode
	m.input = textarea.New()
	m.input.CharLimit = 0
	m.input.MaxHeight = 0
	m.input.Prompt = ""
	m.input.ShowLineNumbers = false
	m.input.SetWidth(max(5, m.width-2))
	m.input.SetHeight(max(1, m.height-6))
	m.input.SetValue(value)
	return m.input.Focus()
}
func (m *consoleUI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	p := m.p
	switch v := msg.(type) {
	case shellExit:
		m.load()
		if v.err != nil {
			m.note = v.err.Error()
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width = v.Width
		m.height = v.Height
		if m.mode != "" && m.mode != "busy" {
			m.input.SetWidth(max(5, v.Width-2))
			m.input.SetHeight(max(1, v.Height-6))
		}
		return m, nil
	case fragment:
		m.preview += string(v)
		return m, m.wait
	case completed:
		m.cancel()
		m.cancel = nil
		m.mode = ""
		m.note = v.message
		m.offset = 0
		if v.err != nil {
			m.note = v.err.Error()
		} else {
			m.block = 0
		}
		return m, nil
	}
	key, ok := msg.(tea.KeyMsg)
	k := key.String()
	if m.mode == "busy" {
		if k == "esc" || k == "ctrl+c" {
			m.cancel()
		}
		return m, nil
	}
	if m.mode != "" && m.mode != "quit" && m.mode != "override" {
		if k == "esc" {
			m.mode = ""
			return m, nil
		}
		if k == "ctrl+s" {
			if m.mode == "shell" {
				name := strings.TrimSpace(m.input.Value())
				args, e := p.Tools.shellArgs(terminalRequest{Shell: name, Confirmed: true})
				if e != nil || !strings.Contains(" bash sh powershell pwsh cmd ", " "+name+" ") {
					m.note = "셸 이름을 확인하세요"
					return m, nil
				}
				cmd := exec.Command(args[0], args[1:]...)
				cmd.Dir = p.root.Name()
				cmd.Env = p.Tools.environment()
				m.mode = ""
				return m, tea.ExecProcess(cmd, func(err error) tea.Msg { return shellExit{err} })
			}
			if m.mode != "edit" {
				return m, m.start(m.mode)
			}
			err := p.act(command{Action: "edit", Version: p.Version, Changes: []change{{p.Files[m.index], m.base, m.input.Value()}}})
			if err == nil {
				m.mode = ""
				m.block = 0
				m.note = ""
			} else {
				m.note = err.Error()
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	if !ok {
		return m, nil
	}
	act := func(action, choice string, override bool) {
		c := command{Action: action, Version: p.Version, Choice: choice, Override: override}
		if action == "decide" {
			c.ID = p.Review[0].Blocks[m.block].ID
		}
		if action == "approve" && !override {
			if e := p.syntaxGuard(c); e != nil || p.Audit != nil && p.Audit.Blocked {
				m.mode = "override"
				m.note = "검사 오류 · 예외 저장 Y / 취소 Esc"
				return
			}
		}
		if e := p.act(c); e != nil {
			m.note = e.Error()
			return
		}
		m.note = p.Result
		m.offset = 0
		if len(p.Review) == 0 {
			m.block = 0
			m.load()
		}
	}
	if m.mode != "" {
		mode := m.mode
		m.mode = ""
		m.note = ""
		if k == "Y" {
			if mode == "quit" {
				return m, tea.Quit
			}
			act("approve", "", true)
		}
		return m, nil
	}
	pending := len(p.Review) > 0
	switch k {
	case "q", "ctrl+c":
		if pending {
			m.mode = "quit"
			m.note = "미검토 변경 폐기 후 종료 Y / 취소 Esc"
		} else {
			return m, tea.Quit
		}
	case "pgdown", "j":
		m.offset += max(1, (m.height-7)/2)
	case "pgup", "k":
		m.offset = max(0, m.offset-max(1, (m.height-7)/2))
	case "home":
		m.offset = 0
	case "up", "down", "[", "]":
		step := 1
		if k == "up" || k == "[" {
			step = -1
		}
		if pending {
			n := len(p.Review[0].Blocks)
			m.block = (m.block + n + step) % n
			m.offset = 0
		} else {
			m.index = (m.index + len(p.Files) + step) % len(p.Files)
			m.load()
		}
	case "e", "i", "b", "r", "t", "!":
		if pending || p.ReadOnly {
			break
		}
		if k == "e" {
			return m, m.edit("edit", m.base)
		}
		if k == "i" {
			return m, m.edit("ask", "")
		}
		if !p.Tools.Enabled {
			m.note = "-tools 필요"
			break
		}
		if k == "t" {
			return m, m.edit("checktest", "")
		}
		if k == "!" {
			return m, m.edit("shell", "")
		}
		if k == "b" {
			return m, m.edit("build", "")
		}
		return m, m.edit("run", "")
	case "a", "v", "w":
		if !pending {
			break
		}
		if k == "a" {
			return m, m.edit("audit", p.Prompt)
		}
		if k == "w" {
			return m, m.edit("rewrite", "")
		}
		return m, m.edit("verify", "")
	case "y", "n":
		if pending && !p.Final {
			if k == "y" {
				act("decide", "keep", false)
			} else {
				act("decide", "exclude", false)
			}
		}
	case "enter":
		if pending && !p.Final {
			act("final", "", false)
		}
	case "esc":
		if p.Final {
			act("back", "", false)
		}
	case "s":
		if p.Final {
			act("approve", "", false)
		}
	case "x":
		if pending {
			act("reject", "", false)
		}
	}
	return m, nil
}
func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}
func (m *consoleUI) View() string {
	p := m.p
	color := func(s, c string) string {
		if _, off := os.LookupEnv("NO_COLOR"); off {
			return s
		}
		return lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render(s)
	}
	width := max(1, m.width-1)
	cut := func(s string) string { return ansi.Truncate(s, width, "…") }
	file := p.Files[m.index]
	title := file + " · " + detect(file, m.base)
	body := m.base
	help := "↑↓ 파일 e 편집 i 요청 b 빌드 r 실행 t 테스트 ! 셸 q 종료"
	note := m.note
	if m.mode == "busy" {
		body = m.preview
		help = "Esc 중지"
		note = "작업 중"
	} else if m.mode != "" && m.mode != "quit" && m.mode != "override" {
		label := map[string]string{"ask": "모델 전송", "edit": "직접 편집", "rewrite": "수정 요청", "audit": "원본·후보와 요구사항 전송", "verify": "격리 환경 입력 (wsl / docker / podman / bwrap / ssh) · 프로젝트 전송", "build": "로컬 빌드 승인", "run": "로컬 실행 승인"}[m.mode]
		if m.mode == "shell" {
			label = "사용할 셸 이름 · bash / sh / cmd / powershell / pwsh"
		}
		if m.mode == "checktest" {
			label = "로컬 테스트 실행 승인"
		}
		return color(cut("KIKI · "+safeText(title)), "#FFD34E") + "\n" + cut(label) + "\n" + m.input.View() + "\n" + cut("Ctrl+S 확인 · Esc 취소") + "\n" + cut(safeText(note))
	} else if len(p.Review) > 0 {
		d := p.Review[0]
		if p.Final {
			body, _ = d.selected()
			title = "최종 확인 · " + file
			help = "s 승인 저장 · Esc 뒤로 · x 폐기 · a 리뷰 · v 검증 · w 수정"
		} else {
			h := d.Blocks[m.block]
			title = fmt.Sprintf("승인 대기 %d/%d · %s", m.block+1, len(d.Blocks), file)
			body = fmt.Sprintf("@@ %d · %s @@\n", h.At+1, h.Decision)
			for _, v := range h.Old {
				body += "- " + strings.TrimSuffix(v, "\n") + "\n"
			}
			for _, v := range h.New {
				body += "+ " + strings.TrimSuffix(v, "\n") + "\n"
			}
			help = "↑↓ 블록 y 포함 n 제외 Enter 최종 x 폐기 a 리뷰 v 검사 w 수정"
		}
		if p.Audit != nil {
			for _, a := range p.Audit.Checks {
				body += "\n" + a.Status + " " + a.Evidence + " " + a.Example
			}
		}
		if note == "" {
			note = p.Verification
			if v, e := d.selected(); e == nil {
				if errs := inspect(detect(file, v), v); len(errs) > 0 && m.mode == "" {
					note = fmt.Sprintf("문법 오류 %d행 · %s", errs[0].Line, errs[0].Message)
				}
			}
		}
	} else if p.ReadOnly {
		help = "읽기 전용 · ↑↓ 파일 · q 종료"
	}
	rows := strings.Split(ansi.Hardwrap(safeText(body), width, true), "\n")
	height := max(1, m.height-4)
	off := min(m.offset, max(0, len(rows)-height))
	if m.mode == "busy" {
		off = max(0, len(rows)-height)
	}
	out := []string{color(cut("KIKI · "+safeText(title)), "#FFD34E")}
	for i := 0; i < height; i++ {
		line := ""
		if off+i < len(rows) {
			line = cut(rows[off+i])
			if strings.HasPrefix(line, "+ ") {
				line = color(line, "#86DBB3")
			} else if strings.HasPrefix(line, "- ") {
				line = color(line, "#FF999B")
			} else if detect(file, m.base) != "text" {
				line = syntaxWord.ReplaceAllStringFunc(line, func(word string) string {
					if word[0] == '"' {
						return color(word, "#98D6A4")
					}
					if word[0] == '/' {
						return color(word, "#858D9B")
					}
					if word[0] >= '0' && word[0] <= '9' {
						return color(word, "#F2AC78")
					}
					return color(word, "#C6A6FD")
				})
			}
		}
		out = append(out, line)
	}
	notes := strings.Split(strings.TrimSpace(safeText(note)), "\n")
	return strings.Join(append(out, cut(notes[len(notes)-1]), cut(help), cut("j/k 스크롤 · "+safeText(p.Project))), "\n")
}
