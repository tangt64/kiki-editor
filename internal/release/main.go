// Command release creates web-only packages from an explicit distribution list.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func read(path string) []byte { data, e := os.ReadFile(path); must(e); return data }
func writeFile(path string, fill func(io.Writer)) {
	file, e := os.CreateTemp(filepath.Dir(path), "bundle-*")
	must(e)
	defer os.Remove(file.Name())
	fill(file)
	must(file.Close())
	must(os.Rename(file.Name(), path))
}
func main() {
	if len(os.Args) != 2 || strings.ContainsAny(os.Args[1], "/\\") {
		panic("release VERSION")
	}
	version := os.Args[1]
	must(os.MkdirAll("dist", 0755))
	prefix := "dist/KIKI-Editor-Web-" + version + "-"
	win, linux := prefix+"windows-amd64.zip", prefix+"linux-amd64.tar.gz"
	docs := []string{"COMMUNITY.md", "COMMUNITY.en.md", "TERMINAL_LAB.md", "example.txt", "web/portal-launcher.mjs"}
	packageName := func(path string) string {
		switch path {
		case "COMMUNITY.md":
			return "README.md"
		case "COMMUNITY.en.md":
			return "README.en.md"
		case ".cache/release/kiki":
			return "kiki"
		default:
			return path
		}
	}
	writeFile(win, func(w io.Writer) {
		z := zip.NewWriter(w)
		put := func(name string, data []byte) { f, e := z.Create(name); must(e); _, e = f.Write(data); must(e) }
		for _, name := range append(docs, "setup.ps1", "kiki-web.exe") {
			b := read(name)
			put(packageName(name), b)
			if name == "kiki-web.exe" {
				put(name+".sha256", fmt.Appendf(nil, "%x\n", sha256.Sum256(b)))
			}
		}
		must(z.Close())
	})
	writeFile(linux, func(w io.Writer) {
		gz := gzip.NewWriter(w)
		t := tar.NewWriter(gz)
		for _, path := range append(docs, ".cache/release/kiki") {
			data := read(path)
			name := packageName(path)
			mode := int64(0644)
			if name == "kiki" {
				mode = 0755
			}
			must(t.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(data))}))
			_, e := t.Write(data)
			must(e)
		}
		must(t.Close())
		must(gz.Close())
	})
	writeFile(prefix+"SHA256SUMS.txt", func(w io.Writer) {
		for _, path := range []string{win, linux} {
			_, e := fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(read(path)), filepath.Base(path))
			must(e)
			fmt.Println(path)
		}
	})
}
