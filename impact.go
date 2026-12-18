package main

import (
	"errors"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"path"
	"slices"
	"strconv"
	"strings"
)

type impactNode struct {
	Package           string
	Files             int
	Changed, Affected bool
	Imports, Calls    []string
}
type impactReport struct {
	Nodes   []*impactNode
	Skipped int
	Module  string
}

// Read the selected overlay locally. No build tools or model calls.
func (p *project) impact(c command) (impactReport, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var report impactReport
	if p.Busy || c.Version != p.Version || c.Choice != p.Candidate {
		return report, errors.New("작업 상태를 새로고침하세요")
	}
	if len(p.inputs) > 0 {
		if err := p.validate(p.inputs); err != nil {
			return report, err
		}
	}
	overlay := p.candidates()
	read := func(name string) (string, error) {
		if v, ok := overlay[name]; ok {
			return v, nil
		}
		return p.read(name)
	}
	mod, _ := read("go.mod")
	for line := range strings.SplitSeq(mod, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "module" {
			report.Module = strings.Trim(f[1], "\"")
			break
		}
	}
	nodes := map[string]*impactNode{}
	budget := 16 << 20
	count := 0
	for _, name := range p.Files {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		if count >= 1000 || budget <= 0 {
			report.Skipped++
			continue
		}
		count++
		src, err := read(name)
		budget -= len(src)
		if err != nil || budget < 0 {
			report.Skipped++
			continue
		}
		f, err := parser.ParseFile(gotoken.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			report.Skipped++
			continue
		}
		pkg := path.Join(report.Module, path.Dir(name))
		n := nodes[pkg]
		if n == nil {
			n = &impactNode{Package: pkg}
			nodes[pkg] = n
			report.Nodes = append(report.Nodes, n)
		}
		n.Files++
		if _, ok := overlay[name]; ok {
			for _, d := range p.Review {
				if d.Path == name && d.Base != src {
					n.Changed = true
				}
			}
		}
		for _, imp := range f.Imports {
			v, e := strconv.Unquote(imp.Path.Value)
			if e == nil && report.Module != "" && (v == report.Module || strings.HasPrefix(v, report.Module+"/")) {
				n.Imports = append(n.Imports, v)
			}
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(x ast.Node) bool {
				if len(n.Calls) >= 100 {
					return false
				}
				call, ok := x.(*ast.CallExpr)
				if !ok {
					return true
				}
				var to string
				switch fun := call.Fun.(type) {
				case *ast.Ident:
					to = fun.Name
				case *ast.SelectorExpr:
					if id, ok := fun.X.(*ast.Ident); ok {
						to = id.Name + "." + fun.Sel.Name
					}
				}
				if to != "" {
					n.Calls = append(n.Calls, path.Base(name)+" · "+fn.Name.Name+" → "+to)
				}
				return true
			})
		}
	}
	reverse := map[string][]*impactNode{}
	var queue []*impactNode
	for _, n := range report.Nodes {
		slices.Sort(n.Imports)
		n.Imports = slices.Compact(n.Imports)
		if n.Changed {
			queue = append(queue, n)
		}
		for _, v := range n.Imports {
			reverse[v] = append(reverse[v], n)
		}
	}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, n := range reverse[next.Package] {
			if !n.Changed && !n.Affected {
				n.Affected = true
				queue = append(queue, n)
			}
		}
	}
	return report, nil
}
