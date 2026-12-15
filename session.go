package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type session struct {
	Name, Base, Draft string
	Pending           bool
	Version           int
	path              string
	generate          func(string, string) (string, error)
}
type request struct {
	Action, Text string
	Version      int
}

func read(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	return readText(f)
}

func readText(f io.Reader) (string, error) {
	b, e := io.ReadAll(io.LimitReader(f, 131073))
	if e != nil {
		return "", e
	}
	if !valid(string(b)) {
		return "", errors.New("UTF-8 텍스트 파일만 지원합니다 (최대 128 KiB)")
	}
	return string(b), nil
}

func valid(t string) bool {
	return len(t) <= 131072 && utf8.ValidString(t) && !strings.ContainsRune(t, 0)
}

func (s *session) act(r request) error {
	if r.Action == "state" {
		return nil
	}
	if r.Version != s.Version {
		return errors.New("세션이 변경되었습니다. 새로고침하세요")
	}
	// The console reviews the whole file, so one explicit approval covers every block.
	root, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(s.path)
	p := project{root: root, single: name, allowed: map[string]bool{name: true}}
	p.Version = s.Version
	if s.Pending {
		inputs := []change{{name, s.Base, s.Draft}}
		p.start(inputs, exactProposals(inputs), "", "")
		for _, d := range p.Review {
			for i := range d.Blocks {
				d.Blocks[i].Decision = "keep"
			}
		}
		p.Final = true
	}
	c := command{Action: r.Action, Version: r.Version}
	if err = p.allowedAction(c); err != nil {
		return err
	}
	if r.Action == "ask" || r.Action == "edit" {
		text := r.Text
		if r.Action == "ask" {
			if strings.TrimSpace(text) == "" {
				return errors.New("요청을 입력하세요")
			}
			text, err = s.generate(s.Base, text)
			if err != nil {
				return err
			}
			if strings.TrimSpace(text) == "" {
				return errors.New("빈 모델 응답")
			}
		}
		c.Action = "edit"
		c.Changes = []change{{name, s.Base, text}}
	}
	if err = p.act(c); err != nil {
		return err
	}
	s.Version = p.Version
	s.Pending = len(p.Review) > 0
	s.Draft = ""
	if s.Pending {
		s.Draft, err = p.Review[0].compose(false)
	}
	if r.Action == "approve" {
		s.Base = p.Saved[name]
	}
	return err
}
