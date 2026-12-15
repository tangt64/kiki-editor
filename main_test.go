package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReview(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.go")
	write := func(v string) {
		if e := os.WriteFile(p, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	check := func(want string) {
		if v, e := read(p); e != nil || v != want {
			t.Fatal(v, e)
		}
	}
	write("old")
	calls := 0
	s := session{Base: "old", path: p, generate: func(a, b string) (string, error) { calls++; return "new", nil }}
	act := func(action string, v int, ok bool) {
		t.Helper()
		if e := s.act(request{action, "x", v}); (e == nil) != ok {
			t.Fatal(action, e)
		}
	}
	act("ask", 0, true)
	act("ask", 1, false)
	act("edit", 1, false)
	act("approve", 0, false)
	if calls != 1 {
		t.Fatal(calls)
	}
	check("old")
	act("reject", 1, true)
	check("old")
	act("ask", 2, true)
	act("approve", 3, true)
	check("new")
	act("edit", 4, true)
	write("external")
	act("approve", 5, false)
	check("external")
}
