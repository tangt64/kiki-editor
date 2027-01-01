package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

type toolsInfo struct {
	Programs       map[string]string
	Host, WSL, SSH string
	Enabled        bool
}
type buildOptions struct {
	Environment, Mode, Output string
	Targets                   []string
	CGO                       bool
}
type buildStep struct {
	args []string
	env  []string
}
type buildResult struct {
	Log      string
	OK       bool
	Duration int64
}

func findTools(enabled bool) toolsInfo {
	t := toolsInfo{Enabled: enabled, Host: runtime.GOOS + "/" + runtime.GOARCH, WSL: os.Getenv("KIKI_WSL"), SSH: os.Getenv("KIKI_SSH"), Programs: map[string]string{}}
	for _, name := range strings.Fields("go gopls python python3 node tsc pyright-langserver gcc g++ clang clang++ cl rustc cargo java javac mvn gradle terraform docker podman wsl ssh bwrap pwsh powershell cmd sh bash make") {
		if path, e := exec.LookPath(name); e == nil {
			t.Programs[name] = path
		}
	}
	exe, _ := os.Executable()
	base := filepath.Dir(exe)
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	for tool, path := range map[string]string{"go": "go/bin/go" + ext, "gopls": ".cache/bin/gopls" + ext, "tsc": "node_modules/typescript/bin/tsc", "pyright-langserver": "node_modules/pyright/langserver.index.js"} {
		if t.Programs[tool] != "" {
			continue
		}
		file := filepath.Join(base, path)
		if info, e := os.Stat(file); e == nil && info.Mode().IsRegular() {
			t.Programs[tool] = file
		}
	}
	if t.Programs["python"] == "" {
		t.Programs["python"] = t.Programs["python3"]
	}
	return t
}
func (t toolsInfo) resolve(args []string) ([]string, error) {
	path := t.Programs[args[0]]
	if path == "" {
		return nil, fmt.Errorf("%s 도구를 찾을 수 없습니다", args[0])
	}
	if (args[0] == "tsc" || args[0] == "pyright-langserver") && (strings.HasSuffix(path, ".js") || strings.HasSuffix(path, "bin"+string(os.PathSeparator)+"tsc")) {
		return t.resolve(append([]string{"node", path}, args[1:]...))
	}
	return append([]string{path}, args[1:]...), nil
}
func (t toolsInfo) environment() []string {
	var env []string
	for _, v := range os.Environ() {
		name, _, _ := strings.Cut(strings.ToUpper(v), "=")
		if strings.HasPrefix(name, "KIKI_") {
			continue
		}
		if name == "PATH" && t.Programs["go"] != "" {
			v = "PATH=" + filepath.Dir(t.Programs["go"]) + string(os.PathListSeparator) + os.Getenv("PATH")
		}
		env = append(env, v)
	}
	return env
}

var safeFolder = regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$")
var targets = []string{"windows/amd64", "windows/arm64", "linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"}

func (p *project) plan(c command) ([]buildStep, error) {
	local := c.Environment == "local"
	lang := c.Lang
	if lang == "" {
		lang = detect(c.Path, "")
	}
	if c.Output == "" {
		c.Output = "build"
	}
	if !safeFolder.MatchString(c.Output) || !filepath.IsLocal(c.Output) {
		return nil, errors.New("출력 폴더 이름을 확인하세요")
	}
	out := "./" + c.Output + "/"
	file := "./" + filepath.ToSlash(c.Path)
	run := c.Action == "run"
	check := c.Action == "verify"
	test := c.Action == "checktest"
	windows := local && runtime.GOOS == "windows"
	bin := out + "app"
	if windows {
		bin += ".exe"
	}
	var list []buildStep
	add := func(args ...string) { list = append(list, buildStep{args: args}) }
	has := func(name string) bool { _, e := p.root.Stat(name); return e == nil }
	if test && !(lang == "go" || lang == "rs" && has("Cargo.toml") || lang == "java" && (has("pom.xml") || has("build.gradle") || has("build.gradle.kts"))) {
		return nil, errors.New("테스트는 Go 또는 Cargo, Maven, Gradle 프로젝트에서 지원합니다")
	}
	if (len(c.Targets) > 0) && (lang != "go" || !local || c.Action != "build") {
		return nil, errors.New("다중 대상은 로컬 Go 빌드에서만 지원합니다")
	}
	switch lang {
	case "go":
		pkg := "./" + filepath.ToSlash(filepath.Dir(c.Path))
		if pkg == "./." {
			pkg = "."
		}
		if p.single != "" {
			pkg = file
		}
		if test {
			add("go", "test", pkg)
			break
		}
		selected := c.Targets
		if len(selected) == 0 {
			selected = []string{""}
		}
		if len(selected) > len(targets) {
			return nil, errors.New("빌드 대상 초과")
		}
		for _, target := range selected {
			dest := bin
			env := []string{"CGO_ENABLED=0"}
			if c.CGO {
				env[0] = "CGO_ENABLED=1"
			}
			if target != "" {
				if !slices.Contains(targets, target) {
					return nil, errors.New("지원하지 않는 대상")
				}
				osName, arch, _ := strings.Cut(target, "/")
				dest = out + "app-" + osName + "-" + arch
				if osName == "windows" {
					dest += ".exe"
				}
				env = append(env, "GOOS="+osName, "GOARCH="+arch)
			}
			args := []string{"go", "build", "-o", dest}
			if c.Mode == "debug" {
				args = append(args, "-gcflags=all=-N -l")
			} else {
				args = append(args, "-trimpath", "-ldflags=-s -w")
			}
			list = append(list, buildStep{append(args, pkg), env})
		}
		if run {
			add(bin)
		}
		if check {
			if p.single == "" && p.allowed["go.mod"] {
				pkg = "./..."
			}
			env := list[0].env
			list = append(list, buildStep{[]string{"go", "vet", pkg}, env}, buildStep{[]string{"go", "test", "-json", "-count=1", pkg}, env})
		}
	case "c", "cpp":
		compiler := "gcc"
		alt := "clang"
		if lang == "cpp" {
			compiler = "g++"
			alt = "clang++"
		}
		if local && p.Tools.Programs[compiler] == "" {
			compiler = alt
			if windows && p.Tools.Programs[compiler] == "" && p.Tools.Programs["cl"] != "" {
				compiler = "cl"
			}
		}
		if compiler == "cl" {
			add("cl", "/nologo", "/EHsc", "/Fo"+out+"app.obj", "/Fe"+bin, file)
		} else {
			opt := "-O2"
			if c.Mode == "debug" {
				opt = "-g"
			}
			add(compiler, opt, "-Wall", file, "-o", bin)
		}
		if run {
			add(bin)
		}
	case "rs":
		if has("Cargo.toml") {
			verb := "build"
			if run {
				verb = "run"
			} else if test {
				verb = "test"
			}
			add("cargo", verb, "--target-dir", out+"cargo")
			if check {
				add("cargo", "test", "--target-dir", out+"cargo")
			}
		} else {
			add("rustc", file, "-o", bin)
			if run {
				add(bin)
			}
		}
	case "java":
		if has("pom.xml") && !run {
			verb := "package"
			if test {
				verb = "test"
			}
			add("mvn", verb)
		} else if (has("build.gradle") || has("build.gradle.kts")) && !run {
			verb := "build"
			if test {
				verb = "test"
			}
			add("gradle", verb)
		} else {
			add("javac", "-d", out, file)
			if run {
				add("java", "-cp", out, strings.TrimSuffix(filepath.Base(c.Path), ".java"))
			}
		}
	case "ts", "tsx", "jsx":
		args := []string{"tsc", "--ignoreConfig", "--pretty", "false", "--outDir", out, "--target", "es2022", "--module", "commonjs", "--jsx", "react"}
		if lang == "jsx" {
			args = append(args, "--allowJs")
		}
		add(append(args, file)...)
		if run {
			add("node", out+strings.TrimSuffix(filepath.Base(c.Path), filepath.Ext(c.Path))+".js")
		}
	case "js":
		add("node", "--check", file)
		if run {
			add("node", file)
		}
	case "py":
		add("python", "-X", "pycache_prefix="+out+"pycache", "-m", "py_compile", file)
		if run {
			add("python", file)
		}
	case "tf":
		if run {
			return nil, errors.New("인프라 변경은 별도 절차가 필요합니다")
		}
		add("terraform", "validate", "-no-color")
	case "docker":
		if !local {
			return nil, errors.New("Dockerfile은 저장 후 로컬에서 빌드하세요")
		}
		engine := "docker"
		if p.Tools.Programs[engine] == "" {
			engine = "podman"
		}
		add(engine, "build", "-f", file, "-t", "kiki-local-preview", ".")
		if run {
			add(engine, "run", "--rm", "--network=none", "kiki-local-preview")
		}
	case "sh":
		add("bash", "-n", file)
		if run {
			add("bash", file)
		}
	case "ps1":
		if run {
			add("pwsh", "-NoProfile", "-File", file)
		} else {
			list = append(list, buildStep{[]string{"pwsh", "-NoProfile", "-NonInteractive", "-Command", "$issues=$null; [System.Management.Automation.Language.Parser]::ParseFile((Resolve-Path -LiteralPath $env:SOURCE_FILE),[ref]$null,[ref]$issues) | Out-Null; if($issues){$issues;exit 1}"}, []string{"SOURCE_FILE=" + file}})
		}
	default:
		return nil, errors.New("이 언어는 편집기 진단이나 미리보기를 사용하세요")
	}
	if test && !slices.Contains([]string{"go", "rs", "java"}, lang) {
		return nil, errors.New("이 언어는 테스트 대상이 없습니다")
	}
	return list, nil
}

func (p *project) candidates() map[string]string {
	result := map[string]string{}
	for _, d := range p.Review {
		if text, e := d.selected(); e == nil {
			result[d.Path] = text
		}
	}
	return result
}
func (p *project) archive() ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	overlay := map[string]string{}
	for _, d := range p.Review {
		text, e := d.selected()
		if e != nil {
			return nil, e
		}
		overlay[d.Path] = text
	}
	for _, path := range p.Files {
		if strings.HasPrefix(path, "build/") {
			continue
		}
		text, ok := overlay[path]
		if !ok {
			var err error
			text, err = p.read(path)
			if err != nil {
				return nil, err
			}
		}
		if buf.Len()+len(text) > 32<<20 {
			return nil, errors.New("격리 프로젝트가 32 MiB를 초과합니다")
		}
		if e := tw.WriteHeader(&tar.Header{Name: path, Mode: 0600, Size: int64(len(text))}); e != nil {
			return nil, e
		}
		if _, e := io.WriteString(tw, text); e != nil {
			return nil, e
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
func quoteArg(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
func shellArgs(args []string) string {
	q := make([]string, len(args))
	for i, v := range args {
		q[i] = quoteArg(v)
	}
	return strings.Join(q, " ")
}
func sandboxScript(steps []buildStep, cpu string) string {
	script := "set -eu; umask 077; ulimit -t " + cpu + "; ulimit -f 131072; tar -xf -; mkdir -p build; "
	for _, step := range steps {
		args := slices.Clone(step.args)
		if args[0] == "python" {
			args[0] = "python3"
		}
		script += "env " + shellArgs(append(slices.Clone(step.env), args...)) + "; "
	}
	return script
}
func (t toolsInfo) sandbox(c command, steps []buildStep) ([]string, error) {
	inside := []string{"/bin/sh", "-c", sandboxScript(steps, "100")}
	jail := []string{"bwrap", "--unshare-all", "--die-with-parent", "--new-session", "--clearenv", "--ro-bind", "/usr", "/usr", "--symlink", "usr/bin", "/bin", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64", "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--tmpfs", "/work", "--chdir", "/work", "--setenv", "PATH", "/usr/local/go/bin:/usr/bin:/bin", "--setenv", "HOME", "/tmp", "--setenv", "GOPROXY", "off", "--setenv", "GOTOOLCHAIN", "local", "--setenv", "GOMAXPROCS", "2"}
	// Rocky Linux routes /usr/bin/ld through /etc/alternatives. Recreate
	// just that link inside the sandbox without mounting the host's /etc.
	jail = append(jail, "--symlink", "/usr/bin/ld.bfd", "/etc/alternatives/ld")
	jail = append(jail, inside...)
	switch c.Environment {
	case "wsl":
		if t.WSL != "" {
			return t.resolve(append([]string{"wsl", "-d", t.WSL, "--exec"}, jail...))
		}
	case "bwrap":
		return t.resolve(jail)
	case "ssh":
		if t.SSH != "" && !strings.HasPrefix(t.SSH, "-") {
			return t.resolve([]string{"ssh", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ForwardAgent=no", t.SSH, shellArgs(jail)})
		}
	case "podman", "docker", "wsl-podman", "wsl-docker":
		image := os.Getenv("KIKI_IMAGE")
		if image == "" {
			image = "docker.io/library/golang:1.27"
		}
		if strings.HasPrefix(image, "-") {
			return nil, errors.New("이미지 이름 오류")
		}
		args := []string{strings.TrimPrefix(c.Environment, "wsl-"), "run", "-i", "--rm", "--pull=never", "--network=none", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--read-only", "--pids-limit=128", "--memory=2g", "--user=65534:65534", "--tmpfs", "/tmp:rw,exec,size=1024m", "--tmpfs", "/work:rw,exec,size=256m,mode=1777", "-w", "/work", "-e", "HOME=/tmp", "-e", "GOPROXY=off", "-e", "GOTOOLCHAIN=local", image}
		if strings.HasPrefix(c.Environment, "wsl-") {
			if t.WSL == "" {
				return nil, errors.New("WSL 미설정")
			}
			args = append([]string{"wsl", "-d", t.WSL, "--exec"}, args...)
		}
		return t.resolve(append(args, inside...))
	}
	return nil, errors.New("격리 환경 설정을 확인하세요")
}

type buildLog struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	send func(string) error
}

func (l *buildLog) Write(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := len(data)
	if left := 262144 - l.buf.Len(); left > 0 {
		b := data[:min(n, left)]
		l.buf.Write(b)
		if err := l.send(string(b)); err != nil {
			return 0, err
		}
	}
	return n, nil
}
func (p *project) build(ctx context.Context, c command, emit func(string) error) (buildResult, error) {
	p.mu.Lock()
	if c.Action == "verify" && c.Environment == "local" {
		p.mu.Unlock()
		return buildResult{}, errors.New("격리 환경이 필요합니다")
	}
	if p.Busy || c.Version != p.Version || !p.allowed[c.Path] || !p.Tools.Enabled || !c.Confirmed {
		p.mu.Unlock()
		return buildResult{}, errors.New("빌드 권한, 대상, 작업 상태를 확인하세요 (-tools)")
	}
	local := c.Environment == "local"
	if len(p.Review) > 0 && (local || c.Action != "verify") {
		p.mu.Unlock()
		return buildResult{}, errors.New("검토 후보는 격리 검증만 가능합니다")
	}
	if !local {
		c.Output = "build"
	}
	if c.Output == "" {
		c.Output = "build"
	}
	if c.Action == "verify" && len(p.Review) > 0 {
		if c.Choice != "" && c.Choice != p.Candidate {
			p.mu.Unlock()
			return buildResult{}, errors.New("검토 후보가 변경되었습니다")
		}
		lock, err := p.activeJournal()
		if err != nil {
			p.mu.Unlock()
			return buildResult{}, err
		}
		if lock != nil {
			lock.Close()
		}
	}
	steps, e := p.plan(c)
	if e == nil {
		e = p.validate(p.inputs)
	}
	if e != nil {
		p.mu.Unlock()
		return buildResult{}, e
	}
	var archive []byte
	if !local {
		archive, e = p.archive()
		if e == nil {
			var args []string
			args, e = p.Tools.sandbox(c, steps)
			steps = []buildStep{{args: args}}
		}
	} else {
		e = p.root.MkdirAll(c.Output, 0755)
		if e == nil {
			var stat os.FileInfo
			stat, e = p.root.Lstat(c.Output)
			if e == nil && !stat.IsDir() {
				e = errors.New("잘못된 출력 경로")
			}
		}
	}
	if e != nil {
		if c.Action == "verify" && len(p.Review) > 0 && p.validate(p.inputs) == nil {
			proof := executionResult(c, p.Candidate, "", true)
			proof.Kind, proof.Status = "environment", "검사 준비 실패 · 미실행"
			if err := p.applyVerification(proof, true); err != nil {
				e = err
			}
		}
		p.mu.Unlock()
		return buildResult{}, e
	}
	limit := 3 * time.Minute
	if c.Action == "run" && p.Remote != "" && local {
		limit = 24 * time.Hour
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	p.cancel = cancel
	p.Busy = true
	p.mu.Unlock()
	defer func() { cancel(); p.mu.Lock(); p.Busy = false; p.cancel = nil; p.mu.Unlock() }()
	start := time.Now()
	log := &buildLog{send: emit}
	for _, step := range steps {
		args := step.args
		if local {
			fmt.Fprintln(log, "$", strings.Join(step.env, " "), strings.Join(args, " "))
			if strings.HasPrefix(args[0], "./") {
				args[0] = filepath.Join(p.root.Name(), args[0])
			} else {
				args, e = p.Tools.resolve(args)
				if e != nil {
					break
				}
			}
		} else {
			fmt.Fprintln(log, "$", c.Environment, "·", c.Path)
		}
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = p.root.Name()
		cmd.Env = append(p.Tools.environment(), step.env...)
		cmd.WaitDelay = 2 * time.Second
		if archive != nil {
			cmd.Stdin = bytes.NewReader(archive)
		}
		cmd.Stdout = log
		cmd.Stderr = log
		configureStop(cmd)
		if e = cmd.Run(); e != nil {
			break
		}
	}
	if ctx.Err() != nil {
		e = ctx.Err()
	}
	proof := executionResult(c, p.Candidate, log.buf.String(), e != nil)
	classifyRun(proof, log.buf.String(), e, ctx.Err())
	if e != nil {
		fmt.Fprintln(log, "\nFAIL ·", proof.Status, e)
	} else if c.Action == "verify" {
		fmt.Fprintln(log, "\n"+proof.Status)
	} else if strings.Contains(log.buf.String(), "[no test files]") || strings.Contains(log.buf.String(), "[no tests to run]") {
		fmt.Fprintln(log, "\n실행한 테스트 없음")
	} else {
		fmt.Fprintln(log, "\nPASS")
	}
	p.mu.Lock()
	if len(p.Review) > 0 {
		if err := p.validate(p.inputs); err != nil {
			p.resetEvidence(false)
			p.mu.Unlock()
			return buildResult{}, err
		}
		if err := p.applyVerification(proof, e != nil); err != nil {
			p.mu.Unlock()
			return buildResult{}, err
		}
	}
	p.mu.Unlock()
	return buildResult{log.buf.String(), e == nil, time.Since(start).Milliseconds()}, nil
}
