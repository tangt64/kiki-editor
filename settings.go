package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type modelChoice struct{}
type options map[string]any
type preferences struct {
	User, Project                                options
	Limit                                        int
	Endpoint, LabHost, Writer, Reviewer, Problem string
}

var settingsLock sync.Mutex
var modelName = regexp.MustCompile("^[A-Za-z0-9._:/@+-]{1,128}$")

func validOptions(o options) bool {
	for name, v := range o {
		n, _ := v.(float64)
		str, _ := v.(string)
		switch name {
		case "tabs", "wrap", "auto", "git":
			if _, ok := v.(bool); !ok {
				return false
			}
		case "size":
			if n < 12 || n > 24 || n != float64(int(n)) {
				return false
			}
		case "tab":
			if n != 2 && n != 4 && n != 8 {
				return false
			}
		case "delay":
			if !slices.Contains([]float64{450, 1000, 2500}, n) {
				return false
			}
		case "limit":
			if n < 1 || n > 10000 || n != float64(int(n)) {
				return false
			}
		case "budget":
			if _, ok := v.(float64); !ok || n < 0 || n > 10000 {
				return false
			}
		case "theme":
			if str != "graphite" && str != "midnight" && str != "contrast" {
				return false
			}
		case "mode":
			if str != "debug" && str != "release" {
				return false
			}
		case "shell":
			if !slices.Contains([]string{"default", "pwsh", "cmd", "powershell", "sh", "bash"}, str) {
				return false
			}
		case "writer", "reviewer":
			if !modelName.MatchString(str) || strings.HasPrefix(str, "sk-") || strings.Contains(str, "://") || str == os.Getenv("KIKI_KEY") {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func hostSetting(name string) string {
	u, e := url.Parse(os.Getenv(name))
	if e != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
func (p *project) settingsPath(scope string) (string, error) {
	path, e := profilesPath()
	if e != nil {
		return "", e
	}
	dir := filepath.Join(filepath.Dir(path), "preferences")
	if p.private != "" {
		dir = filepath.Join(p.private, "preferences")
	}
	if scope == "user" {
		return filepath.Join(dir, "user.json"), nil
	}
	if scope != "project" {
		return "", errors.New("잘못된 적용 범위")
	}
	root := p.root.Name()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	return filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(root)))), nil
}
func (p *project) loadSettings() {
	settingsLock.Lock()
	defer settingsLock.Unlock()
	prefs := preferences{User: options{}, Project: options{}, Endpoint: hostSetting("KIKI_URL"), LabHost: hostSetting("KIKI_LAB_URL"), Writer: os.Getenv("KIKI_MODEL"), Reviewer: os.Getenv("KIKI_REVIEW_MODEL")}
	prefs.Limit, _ = strconv.Atoi(os.Getenv("KIKI_REVIEW_LIMIT"))
	if prefs.Limit <= 0 {
		prefs.Limit = 30
	}
	for scope, target := range map[string]*options{"user": &prefs.User, "project": &prefs.Project} {
		path, e := p.settingsPath(scope)
		if e != nil {
			prefs.Problem = "설정 경로를 확인하세요"
			continue
		}
		raw, e := os.ReadFile(path)
		if os.IsNotExist(e) {
			continue
		}
		var opts options
		if e != nil || json.Unmarshal(raw, &opts) != nil || opts == nil || !validOptions(opts) {
			prefs.Problem = "설정 파일 오류 · " + scope
			continue
		}
		*target = opts
	}
	p.Preferences = prefs
	p.Model = prefs.Writer
	p.Reviewer = prefs.Reviewer
	for _, set := range []options{prefs.User, prefs.Project} {
		if v, ok := set["writer"].(string); ok {
			p.Model = v
		}
		if v, ok := set["reviewer"].(string); ok {
			p.Reviewer = v
		}
	}
	if p.Reviewer == "" {
		p.Reviewer = p.Model
	}
}
func (p *project) saveSettings(c command) error {
	if p.Busy || p.ReadOnly || len(p.Review) > 0 || len(p.Plan) > p.Step || c.Version != p.Version || !c.Confirmed || c.Settings == nil || !validOptions(c.Settings) {
		return errors.New("설정 값과 작업 상태를 확인하세요")
	}
	path, e := p.settingsPath(c.Choice)
	if e != nil {
		return e
	}
	if len(c.Settings) > 0 && p.Preferences.Problem != "" {
		return errors.New("설정 파일 오류를 먼저 해결하거나 해당 범위를 초기화하세요")
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	if e = writeSettings(path, c.Settings); e != nil {
		return e
	}
	p.loadSettings()
	p.Version++
	return nil
}
func writeSettings(path string, values any) error {
	settingsLock.Lock()
	defer settingsLock.Unlock()
	raw, e := json.MarshalIndent(values, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), "preferences-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(raw)
	if err := f.Close(); err != nil {
		return err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (p *project) modelContext(ctx context.Context) context.Context {
	if p.Model == "" {
		return ctx
	}
	return context.WithValue(ctx, modelChoice{}, p.Model)
}
