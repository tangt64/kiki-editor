package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"go/parser"
	"go/scanner"
	gotoken "go/token"
	"maps"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

var suffixes = map[string]string{
	"go": "go", "js": "js", "mjs": "js", "cjs": "js", "jsx": "jsx", "ts": "ts", "tsx": "tsx", "mts": "ts", "cts": "ts", "py": "py", "pyw": "py", "json": "json", "html": "html", "htm": "html", "css": "css",
	"yaml": "yaml", "yml": "yaml", "toml": "toml", "xml": "xml", "svg": "xml", "ini": "ini", "properties": "ini", "tf": "tf", "tfvars": "tf", "hcl": "tf", "sh": "sh", "bash": "sh", "zsh": "sh", "ps1": "ps1", "psm1": "ps1", "sql": "sql", "md": "md", "markdown": "md", "c": "c", "h": "c", "cc": "cpp", "cpp": "cpp", "cxx": "cpp", "hpp": "cpp", "rs": "rs", "java": "java", "dockerfile": "docker", "txt": "text",
}

func detect(path, text string) string {
	name := strings.ToLower(filepath.Base(path))
	switch name {
	case "dockerfile", "containerfile":
		return "docker"
	case "makefile", "gnumakefile":
		return "make"
	case "go.mod", "go.sum":
		return "gomod"
	}
	if strings.HasPrefix(name, "dockerfile.") {
		return "docker"
	}
	if lang := suffixes[strings.TrimPrefix(filepath.Ext(name), ".")]; lang != "" {
		return lang
	}
	sample := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if strings.HasPrefix(sample, "#!") {
		line, _, _ := strings.Cut(sample, "\n")
		for _, pair := range [][2]string{{"python", "py"}, {"node", "js"}, {"pwsh", "ps1"}, {"sh", "sh"}} {
			if strings.Contains(line, pair[0]) {
				return pair[1]
			}
		}
	}
	low := strings.ToLower(sample)
	switch {
	case strings.HasPrefix(low, "<!doctype html"), strings.HasPrefix(low, "<html"):
		return "html"
	case strings.HasPrefix(low, "<?xml"):
		return "xml"
	case strings.HasPrefix(sample, "package ") && strings.Contains(sample, "func "):
		return "go"
	case strings.HasPrefix(sample, "apiVersion:") && strings.Contains(sample, "kind:"):
		return "yaml"
	case strings.HasPrefix(sample, "FROM "):
		return "docker"
	case strings.HasPrefix(sample, "def ") && strings.Contains(sample, "):"):
		return "py"
	case strings.HasPrefix(sample, "function "), strings.HasPrefix(sample, "const "):
		return "js"
	case (strings.HasPrefix(sample, "{") || strings.HasPrefix(sample, "[")) && json.Valid([]byte(sample)):
		return "json"
	}
	return "text"
}

type issue struct {
	Line, Column      int
	Message, Severity string
}

func inspect(lang, text string) []issue {
	out := []issue{}
	switch lang {
	case "go":
		_, err := parser.ParseFile(gotoken.NewFileSet(), "source.go", text, parser.AllErrors|parser.SkipObjectResolution)
		if list, ok := err.(scanner.ErrorList); ok {
			for _, item := range list {
				// Use actual offsets rather than positions overridden by //line directives.
				before := text[:min(len(text), max(0, item.Pos.Offset))]
				out = append(out, issue{strings.Count(before, "\n") + 1, 1 + len(utf16.Encode([]rune(before[strings.LastIndex(before, "\n")+1:]))), item.Msg, "error"})
				if len(out) >= 50 {
					break
				}
			}
		}
	case "json":
		var data any
		if err := json.Unmarshal([]byte(text), &data); err != nil {
			pos := 0
			if e, ok := err.(*json.SyntaxError); ok {
				pos = max(0, int(e.Offset)-1)
			}
			before := text[:pos]
			out = append(out, issue{strings.Count(before, "\n") + 1, len(utf16.Encode([]rune(before[strings.LastIndex(before, "\n")+1:]))) + 1, err.Error(), "error"})
		}
	}
	return out
}
func (p *project) syntaxGuard(c command) error {
	if c.Override {
		return nil
	}
	if p.failed != nil && maps.Equal(p.failed, p.candidates()) {
		return errors.New("격리 검증 실패 · 검증 결과를 확인하고 예외 승인하세요")
	}
	for _, d := range p.Review {
		candidate, e := d.compose(true)
		if e != nil {
			return e
		}
		if candidate == d.Base {
			continue
		}
		lang := c.Modes[d.Path]
		if lang == "" {
			lang = detect(d.Path, candidate)
		}
		if issues := inspect(lang, candidate); len(issues) > 0 {
			return fmt.Errorf("%s:%d 문법 오류를 확인하세요 · %s", d.Path, issues[0].Line, issues[0].Message)
		}
	}
	return nil
}
func formatted(text string) (string, error) {
	if !valid(text) {
		return "", errors.New("지원하지 않는 파일입니다")
	}
	b, e := format.Source([]byte(text))
	return string(b), e
}
