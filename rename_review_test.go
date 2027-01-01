package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPythonRenameBehaviorReview(t *testing.T) {
	const old = "def limit(x):\n    return max(0, x)\n"
	const good = "def check(x):\n    return x % 2 == 0\n"
	const rule = "짝수에만 True를 반환한다."
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "qa.py"), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := newProject(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.root.Close()
	p.Reviewer = "Qwen3-8B"
	if err = p.act(command{Action: "edit", Changes: []change{{"qa.py", old, good}}}); err != nil {
		t.Fatal(err)
	}
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		var payload struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Messages) != 2 {
			t.Error("invalid request")
			return
		}
		user := payload.Messages[1].Content
		if !strings.Contains(user, "def check(x)") {
			t.Error("missing candidate")
		}
		if strings.Contains(user, "이름 유지") {
			if !strings.Contains(user, "def limit(x)") {
				t.Error("lost name contract")
			}
			mockAnswer(w, `[{"Status":"fail","Quote":"def check(x):","Evidence":"기존 함수 제거"}]`)
			return
		}
		if strings.Contains(user, "limit(") || strings.Contains(user, "max(") {
			t.Error("included old behavior")
		}
		mockAnswer(w, `[{"Status":"pass","Quote":"return x % 2 == 0","Evidence":"0 true, 1 false"}]`)
	})
	c := command{Action: "audit", Choice: p.Candidate, Version: p.Version, Text: rule, Confirmed: true}
	p.Audit = &assessment{Model: p.Reviewer, Requirements: []string{rule}, Blocked: true}
	s, e := p.audit(t.Context(), c)
	if e != nil || s.Cached || s.Audit.Blocked || s.Audit.Rename != "limit → check" || s.Audit.Checks[0].Line != 2 {
		t.Fatal(s, e)
	}
	c.Text = "limit 이름 유지"
	s, e = p.audit(t.Context(), c)
	if e != nil || !s.Audit.Blocked || s.Audit.Rename != "" {
		t.Fatal(s, e)
	}
	for _, tc := range []struct {
		src   string
		rules []string
	}{
		{good, []string{rule, "기존 호출부와 호환"}}, {"@decorator\n" + good, []string{rule}}, {good + old, []string{rule}}, {old, []string{rule}},
	} {
		if behaviorRename(change{"qa.py", old, tc.src}, planBoundaries(tc.src, tc.rules)) != "" {
			t.Fatal(tc)
		}
	}
}

func TestPublicEditorIcon(t *testing.T) {
	const host = "localhost:9191"
	icon, err := assets.ReadFile("web/favicon.ico")
	if err != nil || !bytes.HasPrefix(icon, []byte{0, 0, 1, 0, 3, 0}) {
		t.Fatal("missing icon", err)
	}
	for _, h := range []http.Handler{handler(&project{}, host, "secret"), newGateway(host, filepath.Join(t.TempDir(), "missing"))} {
		for _, tc := range []struct {
			verb, path, hostname string
			code                 int
		}{
			{"GET", "/favicon.ico", host, 200}, {"HEAD", "/favicon.ico", host, 200}, {"GET", "/favicon.ico", "other.invalid", 403}, {"POST", "/favicon.ico", host, 403}, {"POST", "/api", host, 403},
		} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.verb, "http://"+tc.hostname+tc.path, nil))
			if w.Code != tc.code {
				t.Fatal(tc, w.Code)
			}
			if tc.code == 200 && (w.Header().Get("Content-Type") != "image/x-icon" || tc.verb == "GET" && !bytes.Equal(w.Body.Bytes(), icon) || tc.verb == "HEAD" && w.Body.Len() != 0) {
				t.Fatal(tc)
			}
		}
	}
}

func TestEditorBootstrapBeforeScriptsLoad(t *testing.T) {
	const host = "localhost:9191"
	for _, h := range []http.Handler{handler(&project{}, host, "secret"), newGateway(host, filepath.Join(t.TempDir(), "missing"))} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/", nil))
		html := w.Body.String()
		if w.Code != 200 || strings.Contains(html, "kiki.exe") || strings.Contains(html, "example.txt") || !strings.Contains(html, `id="root"`) || !strings.Contains(html, `href="/favicon.ico"`) {
			t.Fatal("unexpected bootstrap content", w.Code)
		}
	}
}
