package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"kiki-editor/internal/lab"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Only newly provisioned workspaces receive these files. Never replace user code.
func starter(root string) error {
	if err := os.Mkdir(root, 0700); err != nil {
		return err
	}
	for name, text := range map[string]string{
		"index.html": `<!doctype html><html lang="ko"><meta charset="utf-8"><style>body{background:#131519;color:#e5e7eb;font:20px sans-serif;padding:36px}h1{color:#ffd34e}</style><h1>작은 별 실험실 ✦</h1><p>제목과 색상을 바꾸고 미리보기에서 확인해 보세요.</p></html>`,
		"main.go":    "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfor i := 1; i <= 5; i++ { fmt.Println(i*i) }\n}\n",
		"stars.py":   "for n in range(1, 6):\n    print('★' * n)\n",
		"orbit.svg":  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 360"><rect width="600" height="360" fill="#131519"/><circle cx="300" cy="180" r="70" fill="#ffd34e"/></svg>`,
		"score.js":   "const stars = [1, 3, 5];\nconsole.log(stars.reduce((a,b) => a+b, 0));\n",
	} {
		f, e := os.OpenFile(filepath.Join(root, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		_, e = f.WriteString(text)
		ce := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	return nil
}

func betaAdmin(file, action, name string, days int, input io.Reader, out io.Writer) error {
	if file == "" || !strings.HasSuffix(file, ".accounts.json") {
		return errors.New("별도 -shared 경로(.accounts.json)를 지정하세요")
	}
	path, err := filepath.Abs(file)
	if err != nil {
		return err
	}
	home := filepath.Dir(path)
	if err = os.MkdirAll(home, 0700); err != nil {
		return err
	}
	lock := path + ".lock"
	if err = os.Mkdir(lock, 0700); err != nil {
		return errors.New("계정 파일 잠금을 확인하세요")
	}
	defer os.Remove(lock)
	cfg, _, err := newGateway("", path).config()
	if _, statErr := os.Stat(path); os.IsNotExist(statErr) && action == "add" {
		cfg = sharedConfig{Beta: true, Minutes: 60, Accounts: map[string]account{}}
	} else if err != nil || !cfg.Beta {
		return errors.New("베타 전용 계정 파일을 확인하세요")
	}
	if action == "list" {
		names := []string{}
		for k := range cfg.Accounts {
			names = append(names, k)
		}
		slices.Sort(names)
		for _, k := range names {
			a := cfg.Accounts[k]
			status := "활성"
			if a.Disabled {
				status = "정지"
			} else if !time.Now().Before(a.Until) {
				status = "만료"
			}
			fmt.Fprintln(out, k, status, a.Until.Format(time.RFC3339), a.Run)
		}
		return nil
	}
	if !regexp.MustCompile("^[a-z][a-z0-9_-]{2,31}$").MatchString(name) || days < 1 || days > 90 {
		return errors.New("계정은 영문 소문자로 시작하는 3~32자, 기간은 1~90일입니다")
	}
	a, exists := cfg.Accounts[name]
	if !exists && action != "add" {
		return errors.New("등록되지 않은 계정입니다")
	}
	switch action {
	case "add", "password":
		if action == "add" && exists {
			return errors.New("이미 등록된 계정입니다")
		}
		raw, e := io.ReadAll(io.LimitReader(input, 1025))
		pass := strings.TrimRight(string(raw), "\r\n")
		if e != nil || len(pass) < 12 || len(pass) > 1022 || len(raw) > 1024 || strings.ContainsAny(pass, "\r\n") {
			return errors.New("표준 입력으로 12~1022바이트 비밀번호를 전달하세요")
		}
		a.Hash = passwordKey(pass, rand.Text())
		if action == "add" {
			id := rand.Text()
			base := filepath.Join(home, "workspaces")
			if e = os.MkdirAll(base, 0700); e != nil {
				return e
			}
			root := filepath.Join(base, id)
			if e = starter(root); e != nil {
				return e
			}
			a.Projects = map[string]assignment{"demo": {Root: root, Resource: id, Workspace: id, Allow: []lab.Action{lab.Read, lab.Propose, lab.Approve}}}
			a.Until = time.Now().UTC().AddDate(0, 0, days)
		}
	case "disable":
		a.Disabled = true
	case "enable":
		a.Disabled = false
	case "renew":
		a.Until = time.Now().UTC().AddDate(0, 0, days)
	case "run-on", "run-off":
		a.Run = action == "run-on"
	default:
		return errors.New("add/list/disable/enable/renew/password/run-on/run-off 중 선택하세요")
	}
	cfg.Accounts[name] = a
	if err = writeSettings(path, cfg); err == nil {
		fmt.Fprintln(out, "베타 계정 변경 완료", name, "demo")
	}
	return err
}
