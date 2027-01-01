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
	"time"
	"unicode"
)

type consoleUI struct {
	locker                               reviewLocker
	history                              terminalHistory
	recoveryPath                         string
	recoveryLock                         *os.File
	recovery                             tuiRecovery
	recoveryPending, discardRecovery     bool
	recoveryDigest                       [32]byte
	toolLog                              string
	suiteLog                             bool
	suiteSelection                       map[string]bool
	suiteBefore                          int
	suiteComparison                      []string
	gitView                              repoView
	gitPath, gitDiff                     string
	gitBase, gitCommand                  string
	tabs                                 map[string]tuiTab
	reviewFile                           int
	scope                                map[string]bool
	fileFilter                           string
	secretInput                          string
	renameFrom                           string
	autoReview                           bool
	requirements, lastAction, lastPrompt string
	retryAction, retryPrompt             string
	started                              time.Time
	stopping                             bool
	originView                           bool
	elapsed                              time.Duration
	pad                                  *terminalBuffer
	panel, query, replacement            string
	pick                                 int
	direct, compare, hideNumbers, mono   bool
	p                                    *project
	width, height, index, block, offset  int
	mode, note, base, preview            string
	input                                textarea.Model
	cancel                               context.CancelFunc
	events                               chan tea.Msg
}
type completed struct {
	err     error
	message string
}
type fragment string
type tuiClock time.Time
type shellExit struct{ err error }

var syntaxWord = regexp.MustCompile(`"[^"]*"|//.*|\b(package|import|const|func|var|return|if|else|for|type|struct|switch|case|class|def|function|let|true|false|nil|null)\b|\b[0-9]+\b`)

func runTUI(path string, enabled bool) error {
	p, e := newProject(path, false)
	if e != nil {
		return e
	}
	defer p.root.Close()
	p.Tools = findTools(enabled && !p.ReadOnly)
	p.PythonSuite = p.suiteEnabled()
	m := newTerminal(p)
	m.enableRecovery()
	if m.recoveryLock != nil {
		defer m.recoveryLock.Close()
	}
	_, e = tea.NewProgram(m, tea.WithAltScreen()).Run()
	return e
}
func newTerminal(p *project) *consoleUI {
	p.client = "TUI"
	m := &consoleUI{p: p, width: 80, height: 24, pad: newBuffer(""), tabs: map[string]tuiTab{}}
	m.load()
	if p.single == "" {
		m.panel = "files"
	}
	return m
}
func (m *consoleUI) load() {
	if len(m.p.Files) == 0 {
		return
	}
	v, e := m.p.read(m.p.Files[m.index])
	if e != nil {
		m.note = e.Error()
		return
	}
	m.offset = 0
	m.base = v
	if m.pad != nil {
		m.pad = newBuffer(v)
	}
	m.direct, m.compare = false, false
	m.retryAction, m.retryPrompt, m.requirements = "", "", ""
}
func (m *consoleUI) Init() tea.Cmd               { return m.tick() }
func (m *consoleUI) wait() tea.Msg               { return <-m.events }
func (m *consoleUI) start(action string) tea.Cmd { return m.startWithThread(action, false) }
func (m *consoleUI) startWithThread(action string, conversation bool) tea.Cmd {
	p := m.p
	path := p.Files[m.index]
	c := command{Action: action, Version: p.Version, Text: m.input.Value(), Paths: []string{path}, Bases: map[string]string{path: m.base}, Path: path, Confirmed: true, Choice: p.Candidate}
	if !conversation && action == "ask" && len(m.scope) > 0 {
		c.Paths = nil
		c.Bases = map[string]string{}
		for _, name := range p.Files {
			if m.scope[name] {
				c.Paths = append(c.Paths, name)
				if tab, ok := m.tabs[name]; ok {
					c.Bases[name] = tab.base
				}
			}
		}
		c.Bases[path] = m.base
	}
	if action == "audit" && c.Text == "" {
		c.Text = "요구사항 충족 및 경계값 검토"
	}
	if action == "audit" {
		m.requirements = c.Text
	}
	if action == "hint" {
		d := p.Review[m.reviewFile]
		c.ID = d.Blocks[m.block].ID
		c.Mode = "reviewHint"
		c.Path = d.Path
		c.Slot = p.ReviewHints[c.ID].Level
		c.Text = p.failingTest()
	}
	if action == "verify" {
		c.Environment = m.input.Value()
		c.Path = p.Review[m.reviewFile].Path
	}
	if action == "build" || action == "run" || action == "checktest" {
		c.Environment = "local"
	}
	if action == "rewrite" {
		c.Choice = "repair"
	}
	if conversation {
		c = m.historyCommand("conversation")
		c.Action = action
		c.Text = strings.TrimSpace(m.input.Value())
		c.Paths = []string{c.Path}
		c.Bases = map[string]string{c.Path: m.base}
	}
	return m.runCommand(c)
}

func (m *consoleUI) runCommand(c command) tea.Cmd {
	p, action := m.p, c.Action
	m.lastAction, m.lastPrompt = action, c.Text
	m.retryAction, m.retryPrompt = "", ""
	m.started = time.Now()
	m.elapsed = 0
	m.stopping = false
	m.originView = false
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
		case "hint":
			_, e = p.coach(ctx, c)
		case "model-check":
			_, e = modelRequest(p.modelContext(ctx), "", "Reply with OK.", nil, "Connection check. Reply only OK.", p.Model, nil)
			if e == nil {
				note = "모델 연결 확인 완료"
			}
		case "audit":
			_, e = p.audit(ctx, c)
		case "pythonSuite", "pythonCollect":
			var result snapshot
			result, e = p.runPythonSuite(ctx, c)
			if e == nil && action == "pythonSuite" {
				note = pythonSuiteLog(result.Execution)
			}
		case "verify", "build", "run", "checktest":
			var res buildResult
			res, e = p.build(ctx, c, emit)
			note = fmt.Sprintf("결과 · 성공 %t · %d ms\n%s", res.OK, res.Duration, res.Log)
		default:
			lastPath := ""
			e = p.generate(ctx, c, func(t token) error {
				if lastPath != t.Path {
					lastPath = t.Path
					if err := emit(fmt.Sprintf("\n%s\n", t.Path)); err != nil {
						return err
					}
				}
				return emit(t.Delta)
			})
		}
		m.events <- completed{e, note}
	}()
	return m.wait
}
func (m *consoleUI) tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tuiClock(t) })
}
func (m *consoleUI) automaticAudit() tea.Cmd {
	m.checkpoint()
	m.edit("audit", m.requirements)
	return m.start("audit")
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
	defer func() {
		if m.mode != "busy" {
			m.checkpoint()
		}
	}()
	p := m.p
	switch v := msg.(type) {
	case tuiClock:
		if m.mode == "busy" {
			m.elapsed = time.Since(m.started)
			return m, m.tick()
		}
		return m, m.tick()
	case shellExit:
		m.load()
		if v.err != nil {
			m.note = v.err.Error()
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width = v.Width
		m.height = v.Height
		if m.inputMode() {
			m.input.SetWidth(max(5, v.Width-2))
			m.input.SetHeight(max(1, v.Height-6))
		}
		return m, nil
	case fragment:
		m.preview += string(v)
		return m, m.wait
	case historyReply:
		m.cancel()
		m.cancel = nil
		m.mode = ""
		id := m.historyThread().ID
		m.showHistory(id)
		m.history.scroll = 1 << 28
		if v.err != nil {
			m.note = v.err.Error()
		} else {
			m.note = "답변 완료 · 코드와 검토 상태 유지"
		}
		return m, nil
	case completed:
		m.cancel()
		m.cancel = nil
		m.mode = ""
		m.note = v.message
		if m.lastAction == "pythonCollect" {
			if v.err != nil {
				cmd := m.edit("pythonSuite", m.input.Value())
				m.note = v.err.Error()
				return m, cmd
			}
			m.openSuiteCatalog()
			return m, nil
		}
		if m.lastAction == "hint" {
			m.openPanel("hints")
			if v.err != nil {
				m.note = v.err.Error()
			}
			return m, nil
		}
		m.offset = 0
		if m.lastAction == "pythonSuite" || m.lastAction == "verify" || m.lastAction == "build" || m.lastAction == "run" || m.lastAction == "checktest" {
			m.toolLog = v.message
			if v.err != nil {
				m.toolLog += "\n" + v.err.Error()
			}
			m.openPanel("tool-log")
			m.suiteLog = m.lastAction == "pythonSuite"
			m.note = "Enter 오류 위치 · Esc 닫기"
		}
		if v.err != nil {
			m.note = v.err.Error()
			if m.lastAction == "ask" || m.lastAction == "rewrite" || m.lastAction == "audit" {
				m.retryAction, m.retryPrompt = m.lastAction, m.lastPrompt
				if m.lastAction == "rewrite" {
					m.note += " · F6 재시도"
				} else {
					m.note += " · F7 다시 열기"
				}
			}
		} else {
			if m.lastAction != "audit" && m.lastAction != "verify" && m.lastAction != "pythonSuite" {
				m.block = 0
				m.reviewFile = 0
			}
			if m.lastAction == "audit" {
				m.note = "AI 검토 완료 · Ctrl+E 근거"
			}
			if m.lastAction == "ask" || m.lastAction == "rewrite" {
				m.requirements = p.Prompt
				if m.autoReview && m.pad != nil {
					return m, m.automaticAudit()
				}
			}
		}
		return m, nil
	}
	key, ok := msg.(tea.KeyMsg)
	k := key.String()
	if m.recoveryPending && m.panel == "recovery" {
		if k == "f10" {
			return m, tea.Quit
		}
		if k == "enter" {
			if err := m.restoreRecovery(); err != nil {
				m.note = err.Error()
			}
		}
		if k == "D" {
			m.removeRecovery()
			m.discardRecovery = false
			m.panel = "files"
			if len(p.Files) > 0 && p.single != "" {
				m.panel = ""
			}
		}
		return m, nil
	}
	if len(p.Files) == 0 && m.mode == "" && k == "f10" {
		return m, tea.Quit
	}
	if m.mode == "busy" {
		if k == "esc" || k == "ctrl+c" || key.Type == tea.KeyF2 {
			m.stopping = true
			m.cancel()
		}
		if key.Type == tea.KeyF3 {
			m.originView = true
		}
		if key.Type == tea.KeyF4 {
			m.originView = false
		}
		return m, nil
	}
	if m.mode == "" && ok && !key.Paste && len(p.Review) > 0 && !p.Final {
		if m.panel == "help" && key.Type == tea.KeyF4 {
			m.openPanel("hints")
			return m, nil
		}
		if m.panel == "help" && key.Type == tea.KeyF6 && p.PythonSuite {
			m.panel = ""
			return m, m.edit("pythonSuite", m.suitePaths())
		}
		if m.panel == "hints" {
			return m, m.coachKey(key)
		}
		if m.panel == "suite-catalog" || m.panel == "suite-runs" || m.panel == "suite-compare" || m.panel == "tool-log" && m.suiteLog {
			if cmd, handled := m.suitePanelKey(key); handled {
				return m, cmd
			}
		}
	}
	if m.panel == "locker" && m.mode == "" {
		if ok && key.Type == tea.KeyF10 && !key.Paste {
			m.panel = ""
			if !m.anyDirty() && (len(p.Review) == 0 || p.PendingQA) {
				return m, tea.Quit
			}
			return m, nil
		}
		if ok {
			m.lockerKey(key)
		}
		return m, nil
	}
	if m.panel == "history" && m.mode == "" {
		if !ok {
			return m, nil
		}
		return m, m.historyKey(key)
	}
	if m.inputMode() {
		if m.mode == "pythonSuite" && !key.Paste {
			switch key.Type {
			case tea.KeyF4:
				return m, m.submitSuite(true, false)
			case tea.KeyF5:
				m.mode = ""
				m.openSuiteRuns()
				return m, nil
			case tea.KeyF6:
				return m, m.submitSuite(false, true)
			case tea.KeyF2, tea.KeyCtrlS:
				return m, m.submitSuite(false, false)
			}
		}
		if strings.HasPrefix(m.mode, "history-") && !key.Paste {
			if k == "esc" {
				m.mode = ""
				m.panel = "history"
				return m, nil
			}
			if key.Type == tea.KeyCtrlS || key.Type == tea.KeyF2 {
				return m, m.submitHistory()
			}
		}
		if m.panel == "scope" {
			m.scopeKey(key)
			return m, nil
		}
		if m.mode == "ask" && k == "f3" {
			if m.scope == nil {
				m.scope = map[string]bool{p.Files[m.index]: true}
			}
			m.openPanel("scope")
			return m, nil
		}
		if k == "esc" {
			m.mode = ""
			return m, nil
		}
		if key.Type == tea.KeyCtrlS || key.Type == tea.KeyF2 {
			if m.mode == "git-confirm" || m.mode == "git-commit" {
				err := m.gitApply()
				m.mode = ""
				m.gitRefresh()
				if err != nil {
					m.note = err.Error()
				} else {
					m.note = "Git 작업 완료"
				}
				return m, nil
			}
			if m.mode == "new-file" || m.mode == "new-folder" || m.mode == "rename-file" {
				m.fileConfirmed()
				return m, nil
			}
			if m.mode == "model-name" || m.mode == "reviewer-name" || m.mode == "model-endpoint" {
				m.modelConfirmed()
				return m, nil
			}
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
			if m.mode == "revise" {
				if !key.Paste {
					m.submitRevision()
				}
				return m, nil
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
	if m.pad != nil && m.mode == "" {
		k = m.route(key)
		if k == "" {
			return m, nil
		}
	}
	if key.Paste {
		return m, nil
	}
	act := func(action, choice string, override bool) {
		c := command{Action: action, Version: p.Version, Choice: choice, Override: override}
		if action == "decide" {
			c.ID = p.Review[m.reviewFile].Blocks[m.block].ID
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
		m.compare = false
		if len(p.Review) == 0 {
			m.block = 0
			m.reviewFile = 0
			if action == "reject" && m.direct && k == "resume" {
				m.direct = false
				m.note = "초안 편집으로 돌아왔습니다"
				return
			}
			if action == "approve" {
				m.refreshSavedTabs()
			}
			m.load()
		}
	}
	if m.mode != "" {
		mode := m.mode
		m.mode = ""
		m.note = ""
		if k == "Y" {
			if mode == "quit" {
				if len(p.Review) > 0 {
					act("reject", "", false)
					if len(p.Review) > 0 {
						return m, nil
					}
				}
				m.removeRecovery()
				return m, tea.Quit
			}
			if mode == "discard" {
				act("reject", "", false)
				return m, nil
			}
			act("approve", "", true)
		}
		return m, nil
	}
	pending := len(p.Review) > 0
	switch k {
	case "q", "ctrl+c":
		if p.PendingQA && !m.anyDirty() {
			return m, tea.Quit
		}
		if pending || m.anyDirty() {
			m.mode = "quit"
			m.note = "변경 폐기 후 종료 Y / 취소 Esc"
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
			m.moveReview(step)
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
			prompt := ""
			if m.retryAction == "ask" {
				prompt = m.retryPrompt
			} else {
				m.scope = map[string]bool{p.Files[m.index]: true}
			}
			return m, m.edit("ask", prompt)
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
			prompt := p.Prompt
			if m.requirements != "" {
				prompt = m.requirements
			}
			return m, m.edit("audit", prompt)
		}
		if k == "w" {
			prompt := ""
			if m.retryAction == "rewrite" {
				prompt = m.retryPrompt
			}
			return m, m.edit("rewrite", prompt)
		}
		if p.PythonSuite && strings.HasSuffix(p.Review[m.reviewFile].Path, ".py") {
			return m, m.edit("pythonSuite", m.suitePaths())
		}
		return m, m.edit("verify", "")
	case "y", "n":
		if pending && !p.Final {
			before := p.Candidate
			if k == "y" {
				act("decide", "keep", false)
			} else {
				act("decide", "exclude", false)
			}
			if m.autoReview && m.requirements != "" && before != p.Candidate {
				return m, m.automaticAudit()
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
	case "x", "resume":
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
func (m *consoleUI) tint(s, c string) string {
	if _, off := os.LookupEnv("NO_COLOR"); off || m.mono {
		return s
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render(s)
}
func (m *consoleUI) View() string {
	p := m.p
	color := m.tint
	if m.panel == "history" {
		return m.historyView()
	}
	if m.panel != "" {
		return m.panelView()
	}
	if m.pad != nil && (m.mode == "" || m.mode == "quit") && len(p.Review) == 0 {
		return m.editorView()
	}
	width := max(1, m.width-1)
	cut := func(s string) string { return ansi.Truncate(s, width, "…") }
	file := ""
	if len(p.Files) > 0 {
		file = p.Files[m.index]
	}
	title := file + " · " + detect(file, m.base)
	body := m.base
	help := "↑↓ 파일 e 편집 i 요청 b 빌드 r 실행 t 테스트 ! 셸 q 종료"
	note := m.note
	if m.mode == "busy" {
		body = m.preview
		if m.originView {
			body = m.base
		}
		help = "F2 중지  F3 원본  F4 응답"
		note = fmt.Sprintf("%s · %d초 · 원본 유지", map[string]string{"history-question": "AI 문답", "hint": "블록 힌트", "ask": "코드 생성", "rewrite": "재작성", "audit": "AI 검토", "verify": "격리 검사", "pythonSuite": "Python 테스트", "pythonCollect": "pytest 목록 수집"}[m.lastAction], int(m.elapsed.Seconds()))
		if m.stopping {
			note = "중지 요청 중 · 원본 유지"
		}
	} else if m.inputMode() {
		label := map[string]string{"revise": "후보 직접 수정 · F2 새 후보 검토", "ask": "모델 전송", "edit": "직접 편집", "rewrite": "수정 요청", "audit": "원본·후보와 요구사항 전송", "pythonSuite": "Python 테스트 · 첫 줄 pytest 또는 unittest · 파일 경로 한 줄씩", "verify": "격리 환경 입력 (wsl / docker / podman / bwrap / ssh) · 프로젝트 전송", "build": "로컬 빌드 승인", "run": "로컬 실행 승인"}[m.mode]
		if m.mode == "shell" {
			label = "사용할 셸 이름 · bash / sh / cmd / powershell / pwsh"
		}
		if m.mode == "checktest" {
			label = "로컬 테스트 실행 승인"
		}
		if m.mode == "ask" {
			label += " · " + m.scopeLabel()
		}
		if m.mode == "rewrite" || m.mode == "audit" {
			label += fmt.Sprintf(" · 파일 %d개", len(p.Review))
		}
		if name := map[string]string{"new-file": "새 파일 경로 (F2 생성)", "new-folder": "새 폴더 경로 (F2 생성)", "rename-file": "새 파일 이름/경로 (F2 변경)", "model-name": "세션 생성 모델 이름", "reviewer-name": "세션 검토 모델 이름", "model-endpoint": "세션 모델 HTTP 주소 (HTTPS 또는 로컬)", "model-check": "F2 모델 연결 검사 · 프로젝트 코드 미전송"}[m.mode]; name != "" {
			label = name
		}
		if strings.HasPrefix(m.mode, "history-") {
			label = m.historyLabel()
			title = "AI 코드 이력 · " + m.historyPath()
		}
		if m.mode == "git-confirm" {
			label = "F2 Git " + m.gitCommand + " 확인 · " + m.gitPath
		}
		if m.mode == "git-commit" {
			label = "커밋 메시지 입력 · F2 커밋"
		}
		keys := "F2 확인 · Ctrl+S 확인 · Esc 취소"
		if m.mode == "pythonSuite" {
			keys = "F4 pytest 수집 · F2 실행 · F6 전체 · F5 검사 이력 · Esc 취소"
		}
		return color(cut("KIKI · "+safeText(title)), "#FFD34E") + "\n" + cut(label) + "\n" + m.input.View() + "\n" + cut(keys) + "\n" + cut(safeText(note))
	} else if len(p.Review) > 0 {
		d := p.Review[m.reviewFile]
		file = d.Path
		if p.Final {
			body, _ = d.selected()
			title = fmt.Sprintf("최종 확인 · 파일 %d/%d · %s", m.reviewFile+1, len(p.Review), file)
			help = "F2 승인 저장  F3 다시 검토  Esc 뒤로"
		} else {
			h := d.Blocks[m.block]
			title = fmt.Sprintf("승인 대기 %d/%d · 파일 %d/%d · %s", m.block+1, len(d.Blocks), m.reviewFile+1, len(p.Review), file)
			body = m.diffView(d, h)
			if note == "" {
				note = m.decisions(d)
			}
		}
		if p.Audit != nil && !p.Final {
			for _, a := range p.Audit.Checks {
				body += "\n" + a.Status + " " + a.Evidence + " " + a.Example
			}
		}
		if m.mode == "" {
			if note == "" {
				note = "승인 전 · 원본 유지"
			}
			if p.Verification != "" {
				note += " · " + p.Verification
			}
			if v, e := d.selected(); e == nil {
				if errs := inspect(detect(file, v), v); len(errs) > 0 && m.mode == "" && m.note == "" {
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
			if m.mode != "busy" && !p.Final && !m.compare && strings.HasPrefix(line, "+ ") {
				line = color(line, "#86DBB3")
			} else if m.mode != "busy" && !p.Final && !m.compare && strings.HasPrefix(line, "- ") {
				line = color(line, "#FF999B")
			} else if detect(file, m.base) != "text" {
				line = m.highlight(line)
			}
		}
		out = append(out, line)
	}
	notes := strings.Split(strings.TrimSpace(safeText(note)), "\n")
	if m.pad != nil && m.mode != "busy" && len(p.Review) > 0 {
		return m.frame(out, notes[len(notes)-1])
	}
	return strings.Join(append(out, cut(notes[len(notes)-1]), cut(help), cut("j/k 스크롤 · "+safeText(p.Project))), "\n")
}
