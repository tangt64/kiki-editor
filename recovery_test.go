package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestResumeScope(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	const host = "127.0.0.1:8080"
	p := &project{playOnly: true}
	a := newResume(p, host)
	send := func(a *localResume, key, token, ticket, origin string) (int, map[string]string) {
		r := httptest.NewRequest("POST", "http://"+host+"/local-resume", nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Kiki", token)
		r.Header.Set("X-Kiki-Resume", ticket)
		w := httptest.NewRecorder()
		a.handle(w, r, host, key)
		var data map[string]string
		if w.Code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
		}
		return w.Code, data
	}
	const origin = "http://" + host
	code, first := send(a, "one", "one", "", origin)
	if code != 200 || first["ticket"] == "" || first["draft"] == "" {
		t.Fatal("issue")
	}
	b := newResume(p, host)
	ticket := first["ticket"]
	code, next := send(b, "two", "", ticket, origin)
	if code != 200 || next["ticket"] != ticket || next["token"] != "two" || next["draft"] != first["draft"] {
		t.Fatal("resume")
	}
	expired := "1.old"
	for _, invalid := range []string{"", ticket + "x", expired + "." + mac(a.secret, "resume:"+expired)} {
		if code, _ := send(b, "two", "one", invalid, origin); code != 403 {
			t.Fatal("invalid ticket")
		}
	}
	if code, _ := send(b, "two", "", ticket, "http://other"); code != 403 {
		t.Fatal("origin")
	}
	p.Tools.Enabled = true
	if code, _ := send(newResume(p, host), "two", "", ticket, origin); code != 403 {
		t.Fatal("tools")
	}
}
