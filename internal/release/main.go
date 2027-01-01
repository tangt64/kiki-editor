// Command release creates web-only packages and the ke terminal package from explicit distribution lists.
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
	if (len(os.Args) != 2 && !(len(os.Args) == 3 && os.Args[2] == "ke")) || strings.ContainsAny(os.Args[1], "/\\") {
		panic("release VERSION [ke]")
	}
	version := os.Args[1]
	must(os.MkdirAll("dist", 0755))
	if len(os.Args) == 3 {
		packageKE(version)
		return
	}
	prefix := "dist/KIKI-Editor-Web-" + version + "-"
	win, linux := prefix+"windows-amd64.zip", prefix+"linux-amd64.tar.gz"
	docs := []string{"COMMUNITY.md", "COMMUNITY.en.md", "example.txt", "web/portal-launcher.mjs", "tools/python/worker.py", "tools/python/README.md"}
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

func packageKE(version string) {
	prefix := "dist/KIKI-Editor-ke-" + version + "-"
	archive := prefix + "linux-amd64.tar.gz"
	binary := read("dist/ke")
	writeFile(archive, func(w io.Writer) {
		gz := gzip.NewWriter(w)
		t := tar.NewWriter(gz)
		files := []struct {
			name string
			mode int64
			data []byte
		}{
			{"ke", 0755, binary},
			{"ke.sha256", 0644, fmt.Appendf(nil, "%x\n", sha256.Sum256(binary))},
			{"install-ke.sh", 0755, []byte(strings.ReplaceAll(string(read("install-ke.sh")), "\r\n", "\n"))},
			{"README.md", 0644, read("KE.md")},
			{"README.en.md", 0644, read("KE.en.md")},
			{"example.txt", 0644, read("example.txt")},
			{"tools/python/worker.py", 0644, read("tools/python/worker.py")},
			{"tools/python/README.md", 0644, read("tools/python/README.md")},
		}
		for _, file := range files {
			must(t.WriteHeader(&tar.Header{Name: file.name, Mode: file.mode, Size: int64(len(file.data))}))
			_, err := t.Write(file.data)
			must(err)
		}
		must(t.Close())
		must(gz.Close())
	})
	writeFile(prefix+"SHA256SUMS.txt", func(w io.Writer) {
		_, err := fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(read(archive)), filepath.Base(archive))
		must(err)
	})
	fmt.Println(archive)
}
