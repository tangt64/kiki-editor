package main

import (
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Byte offsets always point to a UTF-8 boundary. Keep the on-disk base
// separate from the LF editing buffer so an external change stays detectable.
type textPoint struct {
	text string
	pos  int
}
type terminalBuffer struct {
	textPoint
	original        string
	undo, redo      []textPoint
	top, left, goal int
}

func newBuffer(base string) *terminalBuffer {
	s := strings.ReplaceAll(base, "\r\n", "\n")
	return &terminalBuffer{textPoint: textPoint{text: s}, original: s, goal: -1}
}

func historyPush(stack []textPoint, v textPoint) []textPoint {
	// Limit each stack to at most 64 snapshots (8 MiB for full-size files).
	if len(stack) >= 64 {
		copy(stack, stack[1:])
		stack = stack[:63]
	}
	return append(stack, v)
}
func (b *terminalBuffer) history(back bool) {
	src, dst := &b.undo, &b.redo
	if !back {
		src, dst = dst, src
	}
	n := len(*src)
	if n == 0 {
		return
	}
	*dst = historyPush(*dst, b.textPoint)
	b.textPoint = (*src)[n-1]
	(*src)[n-1] = textPoint{}
	*src = (*src)[:n-1]
	b.goal = -1
}
func (b *terminalBuffer) change(from, to int, s string) string {
	if len(b.text)-(to-from)+len(s) > 131072 || !valid(s) {
		return "편집 한도 128 KiB 또는 입력 형식을 확인하세요"
	}
	if b.text[from:to] == s {
		return ""
	}
	b.undo = historyPush(b.undo, b.textPoint)
	b.redo = nil
	b.textPoint = textPoint{b.text[:from] + s + b.text[to:], from + len(s)}
	b.goal = -1
	return ""
}
func (b *terminalBuffer) bounds() (int, int) {
	start := strings.LastIndexByte(b.text[:b.pos], '\n') + 1
	n := strings.IndexByte(b.text[b.pos:], '\n')
	if n < 0 {
		return start, len(b.text)
	}
	return start, b.pos + n
}
func expandLine(s string) string { return safeText(strings.ReplaceAll(s, "\t", "    ")) }
func (b *terminalBuffer) moveLines(delta int) {
	start, end := b.bounds()
	if b.goal < 0 {
		b.goal = ansi.StringWidth(expandLine(b.text[start:b.pos]))
	}
	for delta < 0 && start > 0 {
		end = start - 1
		start = strings.LastIndexByte(b.text[:end], '\n') + 1
		delta++
	}
	for delta > 0 && end < len(b.text) {
		start = end + 1
		end = len(b.text)
		if n := strings.IndexByte(b.text[start:], '\n'); n >= 0 {
			end = start + n
		}
		delta--
	}
	b.pos = start
	cells := 0
	for _, r := range b.text[start:end] {
		cells += ansi.StringWidth(expandLine(string(r)))
		if cells > b.goal {
			break
		}
		b.pos += utf8.RuneLen(r)
	}
}
func typed(key tea.KeyMsg) string {
	if key.Alt {
		return ""
	}
	switch key.Type {
	case tea.KeySpace:
		return " "
	case tea.KeyRunes:
		return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(key.Runes))
	}
	return ""
}
func (b *terminalBuffer) key(key tea.KeyMsg, height int, readonly bool) string {
	if key.Type == tea.KeyRunes && !key.Alt {
		if readonly {
			return "읽기 전용"
		}
		return b.change(b.pos, b.pos, typed(key))
	}
	k := key.String()
	if k == "up" || k == "down" || k == "pgup" || k == "pgdown" {
		b.moveLines(map[string]int{"up": -1, "down": 1, "pgup": -height, "pgdown": height}[k])
		return ""
	}
	b.goal = -1
	_, prev := utf8.DecodeLastRuneInString(b.text[:b.pos])
	_, next := utf8.DecodeRuneInString(b.text[b.pos:])
	switch k {
	case "left":
		b.pos -= prev
	case "right":
		b.pos += next
	case "home", "ctrl+a":
		b.pos, _ = b.bounds()
	case "end":
		_, b.pos = b.bounds()
	case "ctrl+home":
		b.pos = 0
	case "ctrl+end":
		b.pos = len(b.text)
	default:
		if readonly {
			return "읽기 전용"
		}
		switch k {
		case "backspace", "ctrl+h":
			return b.change(b.pos-prev, b.pos, "")
		case "delete":
			return b.change(b.pos, b.pos+next, "")
		case "enter":
			return b.change(b.pos, b.pos, "\n")
		case "tab":
			return b.change(b.pos, b.pos, "\t")
		case " ":
			return b.change(b.pos, b.pos, " ")
		}
	}
	return ""
}
func (b *terminalBuffer) find(s string, next bool) bool {
	if s == "" {
		return false
	}
	start := b.pos
	if next && strings.HasPrefix(b.text[start:], s) {
		start += len(s)
	}
	n := strings.Index(b.text[start:], s)
	if n >= 0 {
		b.pos = start + n
	} else if n = strings.Index(b.text, s); n >= 0 {
		b.pos = n
	} else {
		return false
	}
	b.goal = -1
	return true
}
