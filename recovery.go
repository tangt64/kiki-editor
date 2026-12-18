package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type localResume struct{ scope, secret string }

func mac(secret, data string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

// Keep the installation secret out of the editable project and out of HTML.
func resumeSecret(root string) (string, error) {
	cfg, err := profilesPath()
	if err != nil {
		return "", err
	}
	dir, err := filepath.Abs(filepath.Dir(cfg))
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if root != "" {
		if rel, e := filepath.Rel(root, dir); e == nil && filepath.IsLocal(rel) {
			return "", fmt.Errorf("config inside workspace")
		}
	}
	path := filepath.Join(dir, "local-resume.key")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		secret := rand.Text()
		_, err = f.WriteString(secret)
		closeErr := f.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
		return secret, nil
	}
	if !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 26 || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return "", fmt.Errorf("unsafe key")
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) != 26 {
		return "", fmt.Errorf("unavailable key")
	}
	return string(data), nil
}
func newResume(p *project, host string) *localResume {
	root := ""
	if p.root != nil {
		var err error
		root, err = filepath.EvalSymlinks(p.root.Name())
		if err != nil {
			return nil
		}
	}
	configRoot := root
	if p.single != "" {
		configRoot = ""
	}
	secret, err := resumeSecret(configRoot)
	if err != nil {
		secret = rand.Text()
	}
	context := fmt.Sprintf("%q/%q/%q/%t/%t/%t", host, root, p.single, p.playOnly, p.Tools.Enabled, p.ReadOnly)
	derived := mac(secret, context)
	return &localResume{mac(derived, "scope"), derived}
}
func (a *localResume) handle(w http.ResponseWriter, r *http.Request, host, key string) {
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+host {
		http.Error(w, "denied", 403)
		return
	}
	now := time.Now()
	ticket := r.Header.Get("X-Kiki-Resume")
	if r.Header.Get("X-Kiki") == key && key != "" {
		body := strconv.FormatInt(now.Add(8*time.Hour).UnixMilli(), 10) + "." + rand.Text()
		ticket = body + "." + mac(a.secret, "resume:"+body)
	} else {
		parts := strings.Split(ticket, ".")
		until, err := strconv.ParseInt(parts[0], 10, 64)
		if len(parts) != 3 || err != nil || until <= now.UnixMilli() || !hmac.Equal([]byte(parts[2]), []byte(mac(a.secret, "resume:"+parts[0]+"."+parts[1]))) {
			http.Error(w, "denied", 403)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"ticket": ticket, "token": key, "draft": mac(a.secret, "draft")})
}
