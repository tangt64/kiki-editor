package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"
)

//go:embed index.html web/kiki.js web/kiki.css
var assets embed.FS

func serve(path string, tests, enabled bool) {
	p, e := newProject(path, tests)
	if e != nil {
		log.Fatal(e)
	}
	defer p.root.Close()
	defer p.closeLinks()
	p.Tools = findTools(enabled && !p.ReadOnly)
	l, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *listenPort))
	if e != nil {
		log.Fatal(e)
	}
	host := l.Addr().String()
	key := rand.Text()
	fmt.Printf("http://%s/#%s\n", host, key)
	server := http.Server{ReadTimeout: 10 * time.Second, Handler: handler(p, host, key)}
	if *tunnel {
		go waitDisconnect(&server)
	}
	if err := server.Serve(l); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func handler(p *project, host, key string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != host {
			http.Error(w, "host", 403)
			return
		}
		if r.URL.Path == "/terminal" {
			p.terminal(w, r, host, key)
			return
		}
		if r.Method == "GET" {
			name, kind := "index.html", "text/html"
			switch r.URL.Path {
			case "/":
			case "/kiki.js":
				name = "web/kiki.js"
				kind = "text/javascript"
			case "/kiki.css":
				name = "web/kiki.css"
				kind = "text/css"
			default:
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", kind+"; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
			b, _ := assets.ReadFile(name)
			if p == nil && name == "index.html" {
				b = bytes.Replace(b, []byte("<html "), []byte("<html data-shared "), 1)
			}
			w.Write(b)
			return
		}
		if r.URL.Path != "/api" || r.Method != "POST" || r.Header.Get("X-Kiki") != key {
			http.Error(w, "denied", 403)
			return
		}
		var c command
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&c) != nil {
			http.Error(w, "잘못된 요청 또는 크기 초과", 400)
			return
		}
		enc := json.NewEncoder(w)
		if p.access != nil && !p.access.permit(c) {
			http.Error(w, "권한 없음", 403)
			return
		}
		if p.ReadOnly && c.Action != "state" && c.Action != "read" && c.Action != "inspect" && c.Action != "gitDiff" && c.Action != "labPreview" {
			http.Error(w, "읽기 전용 작업공간", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fail := func(e error) { http.Error(w, e.Error(), 409) }
		switch c.Action {
		case "journal", "repository":
			var out any
			var err error
			if c.Action == "journal" {
				out, err = p.journalAction(c)
			} else {
				out, err = p.repository(r.Context(), c)
			}
			if err != nil {
				fail(err)
				return
			}
			enc.Encode(out)
			return
		case "labPreview":
			if !*tunnel || !c.Confirmed || p.Remote == "" {
				http.Error(w, "denied", 403)
				return
			}
			html, err := previewService(r.Context(), *labPort)
			if err != nil {
				fail(err)
				return
			}
			enc.Encode(map[string]string{"HTML": html})
		case "settings":
			p.mu.Lock()
			defer p.mu.Unlock()
			if e := p.saveSettings(c); e != nil {
				fail(e)
				return
			}
			enc.Encode(p.snapshot)
			return
		case "profiles", "register", "connect", "disconnect", "browse":
			result, e := p.workspace(r.Context(), c)
			if e != nil {
				fail(e)
				return
			}
			enc.Encode(result)
			return
		case "gitDiff":
			out, e := p.gitDiff(r.Context(), c.Path)
			if e != nil {
				fail(e)
				return
			}
			enc.Encode(map[string]string{"Log": out})
			return
		case "audit", "criteria":
			result, e := p.audit(r.Context(), c)
			if e != nil {
				fail(e)
				return
			}
			enc.Encode(result)
			return
		case "terminalAI":
			reply, e := p.terminalAI(r.Context(), c)
			if e != nil {
				fail(e)
				return
			}
			enc.Encode(map[string]string{"Text": reply})
			return
		case "inspect", "format", "lsp":
			p.mu.Lock()
			allowed := p.allowed[c.Path]
			p.mu.Unlock()
			if !valid(c.Text) {
				http.Error(w, "지원하지 않는 파일입니다", 400)
				return
			}
			if c.Action == "format" {
				b, e := formatted(c.Text)
				if e != nil {
					fail(e)
					return
				}
				enc.Encode(map[string]string{"Text": b})
				return
			}
			if !allowed {
				http.Error(w, "파일을 찾을 수 없습니다", 400)
				return
			}
			if c.Lang == "" {
				c.Lang = detect(c.Path, c.Text)
			}
			if c.Action == "lsp" {
				if !p.Tools.Enabled {
					http.Error(w, "-tools 옵션이 필요합니다", 403)
					return
				}
				answer, e := p.lsp(r.Context(), c)
				if e != nil {
					fail(e)
					return
				}
				enc.Encode(answer)
				return
			}
			enc.Encode(map[string]any{"Lang": c.Lang, "Issues": inspect(c.Lang, c.Text)})
		case "stop":
			p.mu.Lock()
			if p.cancel != nil {
				p.cancel()
			}
			p.mu.Unlock()
			enc.Encode(true)
		case "build", "run", "verify", "checktest":
			w.Header().Set("Content-Type", "application/x-ndjson")
			result, e := p.build(r.Context(), c, func(data string) error {
				if e := enc.Encode(map[string]string{"Log": data}); e != nil {
					return e
				}
				return http.NewResponseController(w).Flush()
			})
			if e != nil {
				enc.Encode(map[string]string{"Error": e.Error()})
				return
			}
			enc.Encode(map[string]buildResult{"State": result})
		case "ask", "rewrite", "next":
			w.Header().Set("Content-Type", "application/x-ndjson")
			err := p.generate(r.Context(), c, func(t token) error {
				if err := enc.Encode(t); err != nil {
					return err
				}
				return http.NewResponseController(w).Flush()
			})
			if err != nil {
				enc.Encode(map[string]string{"Error": err.Error()})
				return
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			enc.Encode(map[string]snapshot{"State": p.snapshot})
		case "test":
			out, e := p.test(r.Context(), c)
			if e != nil {
				fail(e)
				return
			}
			enc.Encode(map[string]string{"Log": out})
		default:
			p.mu.Lock()
			defer p.mu.Unlock()
			switch c.Action {
			case "state":
				if !p.Busy && len(p.Review) == 0 {
					if e := p.scan(); e != nil {
						fail(e)
						return
					}
				}
			case "read":
				text, e := p.read(c.Path)
				if e != nil {
					fail(e)
					return
				}
				enc.Encode(map[string]string{"Base": text, "Lang": detect(c.Path, text)})
				return
			default:
				if c.Action == "approve" && p.Final {
					if err := p.syntaxGuard(c); err != nil {
						fail(err)
						return
					}
				}
				if e := p.act(c); e != nil {
					fail(e)
					return
				}
			}
			enc.Encode(p.snapshot)
		}
	})
}
