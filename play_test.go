package main

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
)

func TestPlayInput(t *testing.T) {
	for _, lang := range []string{"py", "go", "js", "c", "cpp"} {
		b, steps, e := playInput(lang, "★")
		if e != nil || len(steps) == 0 {
			t.Fatal(lang, e)
		}
		r := tar.NewReader(bytes.NewReader(b))
		h, e := r.Next()
		if e != nil || h.Name != "main."+lang {
			t.Fatal(e)
		}
		data, e := io.ReadAll(r)
		if e != nil || string(data) != "★" {
			t.Fatal(e)
		}
		if _, e = r.Next(); e != io.EOF {
			t.Fatal("unexpected extra file")
		}
	}
	for _, s := range []string{"", "  ", strings.Repeat("x", 131073)} {
		if _, _, e := playInput("py", s); e == nil {
			t.Fatal("invalid text")
		}
	}
	if _, _, e := playInput("../", "x"); e == nil {
		t.Fatal("invalid language")
	}
}
func TestPlayGate(t *testing.T) {
	p := devProject(t)
	p.Tools.Programs["bwrap"] = "unused"
	for _, mutate := range []func(*project, *command){
		func(p *project, c *command) { c.Confirmed = false },
		func(p *project, c *command) { c.Environment = "local" },
		func(p *project, c *command) { c.Environment = "ssh" },
		func(p *project, c *command) { c.Version++ },
		func(p *project, c *command) { p.Review = []proposal{{}} },
		func(p *project, c *command) { p.Remote = "lab" },
		func(p *project, c *command) { p.Tools.Enabled = false },
	} {
		q := &project{snapshot: p.snapshot}
		c := command{Version: q.Version, Confirmed: true, Lang: "py", Text: "print(1)", Environment: "bwrap"}
		mutate(q, &c)
		_, err := q.play(context.Background(), c, nil)
		if err == nil || !strings.Contains(err.Error(), "로컬") || q.Busy {
			t.Fatal(err)
		}
	}
}
