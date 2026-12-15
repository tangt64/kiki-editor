package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

// A lab console is a client of the same authenticated gateway, never a second SSH login.
func labConsole(root string, input io.Reader, out io.Writer) error {
	root = strings.TrimSuffix(root, "/")
	key := "login"
	request := func(path string, body, dest any) error {
		data, e := json.Marshal(body)
		if e != nil {
			return e
		}
		req, e := http.NewRequest("POST", root+path, bytes.NewReader(data))
		if e != nil {
			return e
		}
		req.Header.Set("X-Kiki", key)
		resp, e := workerHTTP.Do(req)
		if e != nil {
			return e
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("%s (%d) 권한, 세션 또는 검토 상태를 확인하세요", path, resp.StatusCode)
		}
		d := json.NewDecoder(resp.Body)
		if strings.Contains(resp.Header.Get("Content-Type"), "ndjson") {
			for {
				var event struct {
					State *snapshot
					Error string
				}
				if e = d.Decode(&event); e != nil {
					return e
				}
				if event.Error != "" {
					return errors.New("생성 중단")
				}
				if event.State != nil {
					*dest.(*snapshot) = *event.State
					return nil
				}
			}
		}
		return d.Decode(dest)
	}
	code := os.Getenv("KIKI_LAB_CODE")
	os.Unsetenv("KIKI_LAB_CODE")
	if code == "" {
		return errors.New("일회성 KIKI_LAB_CODE가 필요합니다")
	}
	var result struct {
		Key, Root string
		Scope     struct{ Project, Resource string }
	}
	if e := request("/lab/exchange", map[string]string{"Code": code}, &result); e != nil {
		return e
	}
	key = result.Key
	defer request("/logout", nil, new(bool))
	fmt.Fprintln(out, safeText(result.Scope.Project+" / "+result.Scope.Resource+" / "+result.Root))
	fmt.Fprintln(out, "/read 파일 · /activate · /ask 파일 요청 · /keep · /approve · /reject · /quit")
	sc := bufio.NewScanner(input)
	var state snapshot
	if e := request("/api", command{Action: "state"}, &state); e != nil {
		return e
	}
	fmt.Fprintln(out, safeText(strings.Join(state.Files, " ")))
	for sc.Scan() {
		op, value, _ := strings.Cut(sc.Text(), " ")
		c := command{Version: state.Version}
		switch op {
		case "/quit":
			return nil
		case "/activate":
			if e := request("/lab/activate", nil, new(any)); e != nil {
				return e
			}
			c.Action = "state"
		case "/read":
			var f struct{ Base string }
			if e := request("/api", command{Action: "read", Path: value}, &f); e != nil {
				return e
			}
			fmt.Fprintln(out, safeText(f.Base))
			continue
		case "/ask":
			file, prompt, ok := strings.Cut(value, " ")
			if !ok {
				continue
			}
			fmt.Fprintln(out, "모델 전송 대상", safeText(file))
			c.Action = "ask"
			c.Text = prompt
			c.Paths = []string{file}
		case "/keep":
			for _, d := range state.Review {
				for _, b := range d.Blocks {
					var next snapshot
					if e := request("/api", command{Action: "decide", Choice: "keep", ID: b.ID, Version: state.Version}, &next); e != nil {
						return e
					}
					state = next
				}
			}
			c.Version = state.Version
			c.Action = "final"
		case "/approve":
			if !state.Final {
				continue
			}
			c.Action = "approve"
		case "/reject":
			c.Action = "reject"
		default:
			continue
		}
		var next snapshot
		if e := request("/api", c, &next); e != nil {
			return e
		}
		state = next
		for _, d := range state.Review {
			text, e := d.compose(state.Final)
			if e != nil {
				return e
			}
			fmt.Fprintln(out, safeText(d.Path+"\n--- 원본\n"+d.Base+"\n+++ 후보\n"+text))
		}
		fmt.Fprintln(out, safeText(state.Result))
	}
	return sc.Err()
}
