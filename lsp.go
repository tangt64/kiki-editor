package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type object = map[string]any
type rpcMessage struct {
	ID             any
	Method         string
	Params, Result json.RawMessage
	Error          *struct{ Message string }
}

func writeRPC(w io.Writer, v object) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	_, e = fmt.Fprintf(w, "Content-Length: %d\r\n\r\n%s", len(b), b)
	return e
}
func readRPC(r *bufio.Reader) (rpcMessage, error) {
	var m rpcMessage
	n := 0
	for {
		line, e := r.ReadString('\n')
		if e != nil {
			return m, e
		}
		if line == "\r\n" {
			break
		}
		if s, ok := strings.CutPrefix(line, "Content-Length:"); ok {
			n, _ = strconv.Atoi(strings.TrimSpace(s))
		}
	}
	if n <= 0 || n > 16<<20 {
		return m, errors.New("잘못된 언어 서버 응답")
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(r, b); e != nil {
		return m, e
	}
	return m, json.Unmarshal(b, &m)
}
func fileURI(path string) string {
	path = filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

type lspPosition struct{ Line, Character int }
type location struct {
	URI   string
	Range struct{ Start lspPosition }
}
type completion struct{ Label, InsertText, Detail string }
type lspResponse struct {
	Items        []completion
	Path         string
	Line, Column int
	Issues       []issue
}

func (p *project) lsp(ctx context.Context, c command) (lspResponse, error) {
	var out lspResponse
	server := []string{"gopls", "serve"}
	id := "go"
	if c.Lang == "py" {
		server = []string{"pyright-langserver", "--stdio"}
		id = "python"
	} else if c.Lang != "go" {
		return out, errors.New("Go와 Python에서 지원합니다")
	}
	args, err := p.Tools.resolve(server)
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	dir, err := filepath.EvalSymlinks(p.root.Name())
	if err != nil {
		return out, err
	}
	uri := fileURI(filepath.Join(dir, c.Path))
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = append(p.Tools.environment(), "GOPROXY=off", "GOTOOLCHAIN=local", "GOTELEMETRY=off")
	configureStop(cmd)
	stdin, e := cmd.StdinPipe()
	if e != nil {
		return out, e
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return out, e
	}
	if e = cmd.Start(); e != nil {
		return out, e
	}
	defer func() { stdin.Close(); cancel(); cmd.Wait() }()
	r := bufio.NewReader(stdout)
	send := func(method string, num int, params object) error {
		v := object{"jsonrpc": "2.0", "method": method, "params": params}
		if num > 0 {
			v["id"] = num
		}
		return writeRPC(stdin, v)
	}
	wait := func(num int) (json.RawMessage, error) {
		for {
			msg, e := readRPC(r)
			if e != nil {
				return nil, fmt.Errorf("언어 서버 응답 실패 · %w", e)
			}
			if msg.Method != "" {
				if msg.ID != nil {
					var reply any
					if msg.Method == "workspace/configuration" {
						var params struct{ Items []any }
						json.Unmarshal(msg.Params, &params)
						reply = make([]any, len(params.Items))
					}
					if e := writeRPC(stdin, object{"jsonrpc": "2.0", "id": msg.ID, "result": reply}); e != nil {
						return nil, e
					}
				}
				if msg.Method == "textDocument/publishDiagnostics" {
					var diag struct {
						URI         string
						Diagnostics []struct {
							Range    struct{ Start lspPosition }
							Message  string
							Severity int
						}
					}
					json.Unmarshal(msg.Params, &diag)
					if strings.EqualFold(diag.URI, uri) {
						out.Issues = nil
						for _, d := range diag.Diagnostics {
							severity := "warning"
							if d.Severity == 1 {
								severity = "error"
							}
							out.Issues = append(out.Issues, issue{d.Range.Start.Line + 1, d.Range.Start.Character + 1, d.Message, severity})
						}
						if num == 0 {
							return nil, nil
						}
					}
				}
				continue
			}
			if msg.ID == float64(num) {
				if msg.Error != nil {
					return nil, errors.New(msg.Error.Message)
				}
				return msg.Result, nil
			}
		}
	}
	if e = send("initialize", 1, object{"processId": nil, "rootUri": fileURI(dir), "workspaceFolders": []object{{"uri": fileURI(dir), "name": filepath.Base(dir)}}, "capabilities": object{"textDocument": object{"publishDiagnostics": object{}, "completion": object{"completionItem": object{"snippetSupport": false}}}}}); e != nil {
		return out, e
	}
	if _, e = wait(1); e != nil {
		return out, e
	}
	if e = send("initialized", 0, object{}); e != nil {
		return out, e
	}
	if e = send("textDocument/didOpen", 0, object{"textDocument": object{"uri": uri, "languageId": id, "text": c.Text, "version": 1}}); e != nil {
		return out, e
	}
	if c.Choice == "diagnostics" {
		_, e = wait(0)
		return out, e
	}
	if c.Choice != "definition" && c.Choice != "completion" {
		return out, errors.New("지원하지 않는 LSP 명령")
	}
	if e = send("textDocument/"+c.Choice, 2, object{"textDocument": object{"uri": uri}, "position": object{"line": c.Line - 1, "character": c.Column - 1}}); e != nil {
		return out, e
	}
	raw, e := wait(2)
	if e != nil {
		return out, e
	}
	if c.Choice == "completion" {
		var list struct{ Items []completion }
		if json.Unmarshal(raw, &list) != nil {
			json.Unmarshal(raw, &list.Items)
		}
		out.Items = list.Items[:min(150, len(list.Items))]
		return out, nil
	}
	var refs []location
	if json.Unmarshal(raw, &refs) != nil {
		var one location
		json.Unmarshal(raw, &one)
		refs = []location{one}
	}
	for _, ref := range refs {
		u, e := url.Parse(ref.URI)
		if e != nil || u.Scheme != "file" {
			continue
		}
		path := u.Path
		if runtime.GOOS == "windows" {
			path = strings.TrimPrefix(path, "/")
		}
		rel, e := filepath.Rel(dir, filepath.FromSlash(path))
		if e != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		p.mu.Lock()
		ok := p.allowed[rel]
		p.mu.Unlock()
		if ok {
			out.Path = rel
			out.Line = ref.Range.Start.Line + 1
			out.Column = ref.Range.Start.Character + 1
			return out, nil
		}
	}
	return out, errors.New("열린 프로젝트 안에서 정의를 찾지 못했습니다")
}
