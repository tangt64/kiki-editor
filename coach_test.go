package main

import (
	"context"
	"encoding/json"
	"kiki-editor/internal/lab"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCoachPermissions(t *testing.T) {
	perms := map[lab.Action]bool{lab.Read: true, lab.SendToModel: true, lab.Propose: true}
	s := accessSession{ctx: context.Background(), grant: lab.Grant{Scope: lab.Scope{Provider: "test", User: "student", Project: "demo", Resource: "local", Workspace: "demo"}, ExpiresAt: time.Now().Add(time.Minute), Permissions: perms}}
	c := command{Action: "coach"}
	if !s.permit(c) {
		t.Fatal("authorized coach denied")
	}
	for _, a := range []lab.Action{lab.Read, lab.Propose, lab.SendToModel} {
		perms[a] = false
		if s.permit(c) {
			t.Fatal("missing required permission", a)
		}
		perms[a] = true
	}
}

func TestCoachGuards(t *testing.T) {
	p := devProject(t)
	c := command{Action: "coach", Mode: "hint", Text: "x=1", Confirmed: true, Version: p.Version}
	for _, mutate := range []func(*project, *command){
		func(p *project, c *command) { c.Confirmed = false },
		func(p *project, c *command) { c.Text = " " },
		func(p *project, c *command) { c.Slot = 3 },
		func(p *project, c *command) { c.Mode = "ask" },
		func(p *project, c *command) { c.Version++ },
		func(p *project, c *command) { p.Review = []proposal{{}} },
		func(p *project, c *command) { p.Plan = []string{"pending"} },
		func(p *project, c *command) { p.ReadOnly = true },
		func(p *project, c *command) { p.Busy = true },
	} {
		q := &project{snapshot: p.snapshot}
		cmd := c
		mutate(q, &cmd)
		if answer, e := q.coach(context.Background(), cmd); e == nil || answer != "" || strings.Contains(e.Error(), "모델") {
			t.Fatal(answer, e)
		}
	}
}

func TestSuggestionRetryBound(t *testing.T) {
	for _, tc := range []struct {
		responses []string
		want      string
	}{
		{[]string{"x=2"}, "x=2"},
		{[]string{"x=1\r\n", "x=2"}, "x=2"},
		{[]string{"x=1", " x=1 "}, ""},
		{[]string{""}, ""},
	} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			i := int(calls.Add(1)) - 1
			if i >= len(tc.responses) {
				http.Error(w, "extra call", 500)
				return
			}
			content := tc.responses[i]
			if i == 1 {
				b, _ := json.Marshal(map[string]string{"code": content})
				content = string(b)
			}
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": content}}}})
		}))
		t.Setenv("KIKI_URL", srv.URL)
		t.Setenv("KIKI_MODEL", "mock")
		t.Setenv("KIKI_KEY", "")
		p := devProject(t)
		c := command{Mode: "suggest", Text: "x=1", Choice: "2로 변경", Confirmed: true, Version: p.Version}
		got, err := p.coach(context.Background(), c)
		srv.Close()
		if got != tc.want || (err == nil) != (tc.want != "") || int(calls.Load()) != len(tc.responses) || p.Busy || p.Version != c.Version || len(p.Review) != 0 {
			t.Fatal(got, err, calls.Load())
		}
	}
}

func TestCoachHiddenAnswers(t *testing.T) {
	p := devProject(t)
	for _, tc := range []struct{ mode, answer, finish string }{
		{"hint", "print(42)", "stop"}, {"hint", "boundary", "length"}, {"suggest", "```go\nx\n```", "stop"}, {"explain", "", "stop"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": tc.finish, "message": map[string]string{"content": tc.answer}}}})
		}))
		t.Setenv("KIKI_URL", srv.URL)
		t.Setenv("KIKI_MODEL", "mock")
		t.Setenv("KIKI_KEY", "")
		c := command{Mode: tc.mode, Text: "x=1", Confirmed: true, Version: p.Version}
		answer, e := p.coach(context.Background(), c)
		srv.Close()
		if e == nil || answer != "" || p.Busy || p.cancel != nil || len(p.Review) > 0 || p.Version != c.Version {
			t.Fatal(answer, e)
		}
	}
}

func TestCoachDesign(t *testing.T) {
	p := devProject(t)
	for _, tc := range []struct {
		reply string
		ok    bool
	}{
		{`{"title":"Test","items":[{"op":"print","target":"x","repeat":1,"value":0}]}`, true},
		{`{"title":"invalid","items":[]}`, false},
		{`{"title":"invalid","items":["script"]}`, false},
		{`console.log(1)`, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct{ Messages []struct{ Content string } }
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 2 || !strings.Contains(body.Messages[1].Content, "demo design") || strings.Contains(body.Messages[1].Content, "package main") {
				t.Error("unexpected model context")
			}
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": tc.reply}}}})
		}))
		t.Setenv("KIKI_URL", srv.URL)
		t.Setenv("KIKI_MODEL", "mock")
		t.Setenv("KIKI_KEY", "")
		c := command{Mode: "design", Lang: "blocks", Text: "demo design", Choice: "print x", Confirmed: true, Version: p.Version}
		reply, err := p.coach(context.Background(), c)
		srv.Close()
		if (err == nil) != tc.ok || tc.ok && reply != tc.reply || p.Busy || len(p.Review) > 0 || p.Version != c.Version {
			t.Fatal(err, reply)
		}
	}
}
