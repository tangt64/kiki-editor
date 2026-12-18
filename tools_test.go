package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLanguageModes(t *testing.T) {
	for _, v := range [][3]string{{"Dockerfile", "", "docker"}, {"makefile", "", "make"}, {"example.txt", "function hi(){}", "text"}, {"script", "#!/usr/bin/env python3", "py"}, {"code", "package main\nfunc main(){}", "go"}, {"cfg", "{\"a\":1}", "json"}, {"hello.TSX", "", "tsx"}, {"deploy", "apiVersion: v1\nkind: Pod", "yaml"}} {
		if got := detect(v[0], v[1]); got != v[2] {
			t.Fatal(v, got)
		}
	}
	if len(inspect("go", "package main\nfunc main( {")) == 0 || len(inspect("json", "{}")) != 0 || len(inspect("json", "{]")) == 0 {
		t.Fatal("inspect")
	}
	if s, e := formatted("package main\nfunc f(){}"); e != nil || !strings.Contains(s, "f() {}") {
		t.Fatal(s, e)
	}
}

const code = "package main\n\nfunc greet() string { return \"KIKI\" }\nfunc main() { println(greet()) }\n"

func devProject(t *testing.T) *project {
	dir := t.TempDir()
	for name, body := range map[string]string{"main.go": code, "go.mod": "module example.org/demo\n\ngo 1.23\n", "test.py": "def greet():\n    return 'KIKI'\nprint(greet())\n", "test.js": "console.log('KIKI')", "test.ts": "const hello: string = 'KIKI';console.log(hello)"} {
		if e := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	p, e := newProject(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { p.root.Close() })
	p.Tools = findTools(true)
	return p
}
func TestReviewGuardHTTP(t *testing.T) {
	p := devProject(t)
	if e := p.act(command{Action: "edit", Changes: []change{{"main.go", code, "package main\nfunc main( {"}}}); e != nil {
		t.Fatal(e)
	}
	for _, b := range p.Review[0].Blocks {
		decide(t, p, b.ID, "keep")
	}
	do(t, p, "final")
	for _, override := range []bool{false, true} {
		b, _ := json.Marshal(command{Action: "approve", Version: p.Version, Override: override})
		r := httptest.NewRequest(http.MethodPost, "http://local/api", bytes.NewReader(b))
		r.Header.Set("X-Kiki", "key")
		rec := httptest.NewRecorder()
		handler(p, "local", "key").ServeHTTP(rec, r)
		if (rec.Code == 200) != override {
			t.Fatal(rec.Body.String())
		}
	}
}
func TestRepairBudget(t *testing.T) {
	p := devProject(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(chunk + done)) })
	if err := p.act(command{Action: "edit", Changes: []change{{"main.go", code, code + "// pending"}}}); err != nil {
		t.Fatal(err)
	}
	p.failed = p.candidates()
	for _, b := range p.Review[0].Blocks {
		decide(t, p, b.ID, "keep")
	}
	do(t, p, "final")
	if !p.FailedReview || p.syntaxGuard(command{}) == nil || p.syntaxGuard(command{Override: true}) != nil {
		t.Fatal("verification lost")
	}
	for i := 0; i < 4; i++ {
		err := p.generate(t.Context(), command{Action: "rewrite", Choice: "repair", Version: p.Version, Text: "fix diagnostic"}, func(token) error { return nil })
		if i < 3 && err != nil || i == 3 && (err == nil || !strings.Contains(err.Error(), "3")) {
			t.Fatal(i, err)
		}
		if p.Final || p.FailedReview {
			t.Fatal("stale decision")
		}
	}
	if data, err := p.read("main.go"); err != nil || data != code {
		t.Fatal("unapproved write")
	}
}
func TestAdapterPlans(t *testing.T) {
	p := devProject(t)
	for _, tool := range []string{"gcc", "g++", "docker", "ssh", "podman"} {
		p.Tools.Programs[tool] = tool
	}
	p.Tools.SSH = "example"
	for lang, want := range map[string]string{"c": "gcc", "cpp": "g++", "rs": "rustc", "java": "javac", "tf": "terraform", "docker": "docker", "sh": "bash", "ps1": "pwsh"} {
		c := command{Action: "build", Path: "example", Lang: lang, buildOptions: buildOptions{Environment: "local"}}
		steps, e := p.plan(c)
		if e != nil || steps[0].args[0] != want {
			t.Fatal(lang, e, steps)
		}
	}
	for env, want := range map[string]string{"docker": "--network=none", "podman": "--pull=never", "ssh": "StrictHostKeyChecking=yes"} {
		c := command{Action: "verify", Path: "main.go", buildOptions: buildOptions{Environment: env}}
		steps, e := p.plan(c)
		if e != nil {
			t.Fatal(e)
		}
		args, e := p.Tools.sandbox(c, steps)
		if e != nil || !strings.Contains(strings.Join(args, " "), want) {
			t.Fatal(env, e, args)
		}
	}
}
func TestBuildGuards(t *testing.T) {
	p := devProject(t)
	c := command{Action: "run", Path: "main.go", buildOptions: buildOptions{Environment: "local"}}
	send := func(string) error { return nil }
	if _, e := p.build(t.Context(), c, send); e == nil {
		t.Fatal("confirmation")
	}
	c.Confirmed = true
	if e := p.act(command{Action: "edit", Changes: []change{{"main.go", code, code + "// review"}}}); e != nil {
		t.Fatal(e)
	}
	c.Version = p.Version
	for _, a := range []string{"build", "run", "verify", "checktest"} {
		c.Action = a
		if _, e := p.build(t.Context(), c, send); e == nil {
			t.Fatal(a)
		}
	}
	if _, e := p.Tools.sandbox(command{}, nil); e == nil {
		t.Fatal("fallback")
	}
	for _, env := range []string{"docker", "podman", "ssh", "wsl"} {
		tools := toolsInfo{Programs: map[string]string{env: env}, SSH: "host", WSL: "distro"}
		c.Environment = env
		args, err := tools.sandbox(c, []buildStep{{args: []string{"go", "test", "."}}})
		if err != nil {
			t.Fatal(err)
		}
		if s := strings.Join(args, " "); !strings.Contains(s, "--network=none") && !strings.Contains(s, "--unshare-all") {
			t.Fatal(args)
		}
	}
}
func TestLocalGo(t *testing.T) {
	p := devProject(t)
	if p.Tools.Programs["go"] == "" {
		t.Skip("go not on PATH")
	}
	c := command{Action: "run", Path: "main.go", Confirmed: true, buildOptions: buildOptions{Environment: "local"}}
	res, e := p.build(t.Context(), c, func(string) error { return nil })
	if e != nil || !res.OK || !strings.Contains(res.Log, "KIKI") {
		t.Fatal(res, e)
	}
}
func TestToolIntegration(t *testing.T) {
	if os.Getenv("KIKI_INTEGRATION") == "" {
		t.Skip("optional SDK checks")
	}
	p := devProject(t)
	base, _ := os.Getwd()
	p.Tools.Programs["gopls"] = filepath.Join(base, ".cache", "bin", "gopls.exe")
	p.Tools.Programs["pyright-langserver"] = filepath.Join(base, "node_modules", "pyright", "langserver.index.js")
	p.Tools.Programs["tsc"] = filepath.Join(base, "node_modules", "typescript", "bin", "tsc")
	for _, lang := range []string{"go", "py"} {
		t.Run("lsp-"+lang, func(t *testing.T) {
			path := "main.go"
			line, col := 4, 24
			if lang == "py" {
				path = "test.py"
				line = 3
				col = 9
			}
			src, _ := p.read(path)
			for _, op := range []string{"definition", "completion"} {
				c := command{Action: "lsp", Choice: op, Lang: lang, Path: path, Text: src, Line: line, Column: col}
				if op == "completion" {
					c.Text = strings.Replace(src, "greet())", "gre)", 1)
				}
				result, e := p.lsp(t.Context(), c)
				if e != nil || op == "definition" && result.Path != path || op == "completion" && len(result.Items) == 0 {
					t.Errorf("%s: path %s items %d err %v", op, result.Path, len(result.Items), e)
				}
			}
		})
	}
	for _, path := range []string{"test.py", "test.js", "test.ts"} {
		t.Run(path, func(t *testing.T) {
			c := command{Action: "run", Confirmed: true, Path: path, buildOptions: buildOptions{Environment: "local"}}
			res, e := p.build(t.Context(), c, func(string) error { return nil })
			if e != nil || !res.OK || !strings.Contains(res.Log, "KIKI") {
				t.Fatal(res, e)
			}
		})
	}
	t.Run("cross", func(t *testing.T) {
		c := command{Action: "build", Confirmed: true, Path: "main.go", buildOptions: buildOptions{Environment: "local", Targets: targets}}
		res, e := p.build(t.Context(), c, func(string) error { return nil })
		if e != nil || !res.OK {
			t.Fatal(res, e)
		}
		for _, target := range targets {
			name := "build/app-" + strings.Replace(target, "/", "-", 1)
			if strings.HasPrefix(target, "windows") {
				name += ".exe"
			}
			if st, e := p.root.Stat(name); e != nil || st.Size() == 0 {
				t.Fatal(name, e)
			}
		}
	})
	t.Run("stop", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip()
		}
		p.root.WriteFile("test.js", []byte("setInterval(()=>{},1000)"), 0600)
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		res, e := p.build(ctx, command{Action: "run", Path: "test.js", Confirmed: true, buildOptions: buildOptions{Environment: "local"}}, func(string) error { return nil })
		if e != nil || res.OK || ctx.Err() == nil {
			t.Fatal(res, e)
		}
	})
}
func TestWSLIsolation(t *testing.T) {
	if os.Getenv("KIKI_WSL") == "" {
		t.Skip("set KIKI_WSL to test")
	}
	p := devProject(t)
	if e := p.act(command{Action: "edit", Changes: []change{{"main.go", code, "package main\nfunc main(){ missing() }"}}}); e != nil {
		t.Fatal(e)
	}
	c := command{Action: "verify", Version: p.Version, Path: "main.go", Confirmed: true, buildOptions: buildOptions{Environment: func() string {
		if env := os.Getenv("KIKI_VERIFY"); env != "" {
			return env
		}
		return "wsl"
	}()}}
	send := func(s string) error { t.Log(s); return nil }
	res, e := p.build(t.Context(), c, send)
	if e != nil || res.OK || !strings.Contains(res.Log, "undefined: missing") {
		t.Fatal(res, e)
	}
	if got, _ := p.read("main.go"); got != code {
		t.Fatal("overwritten")
	}
	do(t, p, "reject")
	c.Version = p.Version
	if res, e = p.build(t.Context(), c, send); e != nil || !res.OK {
		t.Fatal(res, e)
	}
}

func TestWSLNativeCompilers(t *testing.T) {
	if os.Getenv("KIKI_WSL") == "" || os.Getenv("KIKI_NATIVE_TESTS") != "1" {
		t.Skip("requires WSL with GCC and G++")
	}
	for _, file := range []string{"demo.c", "demo.cpp"} {
		t.Run(file, func(t *testing.T) {
			p := devProject(t)
			original := "int main(void){ return missing; }\n"
			if err := p.root.WriteFile(file, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			if err := p.scan(); err != nil {
				t.Fatal(err)
			}
			if err := p.act(command{Action: "edit", Changes: []change{{file, original, "int main(void){ return 0; }\n"}}}); err != nil {
				t.Fatal(err)
			}
			c := command{Action: "verify", Version: p.Version, Path: file, Confirmed: true, buildOptions: buildOptions{Environment: "wsl"}}
			r, err := p.build(t.Context(), c, func(string) error { return nil })
			if err != nil || !r.OK {
				t.Fatal(err, r.Log)
			}
			if got, err := p.read(file); err != nil || got != original {
				t.Fatal("candidate escaped sandbox")
			}
		})
	}
}
