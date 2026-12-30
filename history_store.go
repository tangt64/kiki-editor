package main

import (
	"errors"
	"os"
	"slices"
	"time"
)

// Lock a stable sibling, not the JSON file that is replaced on every write.
// Never hold this lease across a model call. All clients re-read under lock.
func (p *project) lockHistory() (*os.File, error) {
	path, err := p.journalPath(0)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		f, err := lockTUIRecovery(path + ".code-history.lock")
		if err == nil {
			return f, nil
		}
		if time.Now().After(deadline) || os.IsPermission(err) {
			return nil, errors.New("AI 이력 잠금을 얻을 수 없습니다. 설정 폴더와 다른 앱을 확인하세요")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func (p *project) historyClient() string {
	if p.client == "GUI" || p.client == "TUI" {
		return p.client
	}
	return "WEB"
}

func validHistoryClient(client string) bool {
	return slices.Contains([]string{"", "WEB", "GUI", "TUI"}, client)
}

func (t *codeThread) validOrigin() bool {
	if !validHistoryClient(t.Client) {
		return false
	}
	for _, turn := range t.Turns {
		if !validHistoryClient(turn.Client) {
			return false
		}
	}
	return true
}

func validHistoryLevel(level string) bool {
	return slices.Contains([]string{"초급", "중급", "고급"}, level)
}
