package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const webVersion = "1.2.0-beta.1"

func main() {
	version := flag.Bool("version", false, "print KIKI Editor version")
	tui := flag.Bool("tui", false, "keyboard editor")
	desktop := flag.Bool("desktop", false, "native Windows editor")
	storeKey := flag.Bool("store-key", false, "save KIKI_KEY in Windows credentials")
	profile := flag.String("remote", "", "SSH profile name")
	register := flag.String("register", "", "add SSH profile using alias and path")
	writable := flag.Bool("writable", false, "allow writes for this SSH profile")
	favorite := flag.Bool("favorite", false, "favorite SSH profile")
	profiles := flag.Bool("profiles", false, "list SSH profiles")
	forward := flag.Int("forward", 0, "forward loopback service port")
	fetch := flag.String("download", "", "SFTP download relative path")
	browse := flag.Bool("browse", false, "SFTP list workspace")
	gui := flag.Bool("gui", false, "browser interface")
	tests := flag.Bool("test-go", false, "enable manual go test . for trusted projects")
	playground := flag.Bool("playground", false, "open a temporary web playground without a project")
	toolsEnabled := flag.Bool("tools", false, "enable trusted workspace builds and language servers")
	labCLI := flag.Bool("lab-console", false, "use the shared gateway in a console")
	shared := flag.String("shared", "", "shared server configuration path")
	hash := flag.Bool("password-hash", false, "read password from stdin and output a salted hash")
	admin := flag.String("beta-admin", "", "manage preview accounts")
	user := flag.String("beta-user", "", "preview account")
	days := flag.Int("beta-days", 7, "preview invitation lifetime in days")
	demo := flag.Bool("demo", false, "create a new example project")
	flag.Parse()
	ke := filepath.Base(os.Args[0]) == "ke"
	if ke && !*gui && !*desktop {
		*tui = true
	}
	if *admin != "" {
		if e := betaAdmin(*shared, *admin, *user, *days, os.Stdin, os.Stdout); e != nil {
			log.Fatal(e)
		}
		return
	}
	if *demo {
		if flag.NArg() != 1 || *shared != "" || *tunnel || *playground {
			log.Fatal("-demo requires a new local directory")
		}
		if e := starter(flag.Arg(0)); e != nil {
			log.Fatal(e)
		}
		serve(flag.Arg(0), false, *toolsEnabled)
		return
	}
	if *version {
		if strings.EqualFold(filepath.Base(os.Args[0]), "kiki-desktop.exe") {
			fmt.Println("KIKI Editor Desktop " + webVersion)
			return
		}
		if ke {
			fmt.Println("KIKI Editor (ke) " + webVersion)
			return
		}
		fmt.Println("KIKI Editor Web " + webVersion)
		return
	}
	if *hash {
		printHash()
		return
	}
	if *playground {
		if flag.NArg() != 0 || *shared != "" || *tunnel {
			log.Fatal("-playground requires a local session without a project")
		}
		p := &project{playOnly: true}
		p.Tools = findTools(*toolsEnabled)
		serveWeb(p)
		return
	}
	if *shared != "" {
		serveShared(*shared, *desktop, *labCLI)
		return
	}
	if *storeKey {
		if err := desktopKey(true); err != nil {
			fmt.Println(err)
		}
		return
	}
	if *profiles || *register != "" || *profile != "" {
		if err := remote(*profile, *register, *profiles, *favorite, *writable, *browse, *fetch, *forward, *toolsEnabled, *tui, *desktop, flag.Args()); err != nil {
			fmt.Println(err)
		}
		return
	}
	if *desktop || (flag.NArg() == 0 && strings.EqualFold(filepath.Base(os.Args[0]), "kiki-desktop.exe")) {
		_ = desktopKey(false)
		if err := runDesktop(flag.Arg(0), *toolsEnabled); err != nil {
			desktopStartupError(err)
		}
		return
	}
	if flag.NArg() != 1 {
		fmt.Println("kiki [-gui] [-test-go] [-tools] FILE_OR_FOLDER")
		return
	}
	path, e := filepath.EvalSymlinks(flag.Arg(0))
	if ke && *tui && os.IsNotExist(e) {
		path, e = openNewTerminalFile(flag.Arg(0))
	}
	if ke && e != nil {
		log.Fatal(e)
	}
	if e != nil {
		panic(e)
	}
	if *gui {
		serve(path, *tests, *toolsEnabled)
		return
	}
	if *tui {
		if e := runTUI(path, *toolsEnabled); e != nil {
			fmt.Println(e)
		}
		return
	}
	src, e := read(path)
	if e != nil {
		panic(e)
	}
	s := &session{Name: filepath.Base(path), Base: src, path: path, generate: model}

	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 262144)
	fmt.Println("KIKI  /show 원본  /edit 전체 교체 (. 한 줄로 종료)  /quit 종료\n프롬프트 입력 시 파일 전체를 KIKI_URL로 전송합니다.")
	for {
		if s.Pending {
			fmt.Print("REVIEW  /approve 저장  /reject 폐기 > ")
		} else {
			fmt.Print("KIKI > ")
		}
		if !in.Scan() {
			return
		}
		line := in.Text()
		r := request{"ask", line, s.Version}
		switch line {
		case "/quit":
			return
		case "/show":
			display("  ", s.Base)
			continue
		case "/approve", "/reject":
			r.Action = line[1:]
		case "/edit":
			if s.Pending {
				continue
			}
			var b strings.Builder
			for {
				if !in.Scan() {
					return
				}
				if in.Text() == "." {
					break
				}
				fmt.Fprintln(&b, in.Text())
			}
			r.Action = "edit"
			r.Text = b.String()
		default:
			if strings.HasPrefix(line, "/") {
				continue
			}
		}
		if e := s.act(r); e != nil {
			fmt.Println(e)
			continue
		}
		if s.Pending {
			display("- ", s.Base)
			display("+ ", s.Draft)
		} else {
			fmt.Println("OK")
		}
	}
}

func display(prefix, t string) {
	for i, line := range strings.Split(t, "\n") {
		fmt.Printf("%s%4d %q\n", prefix, i+1, line)
	}
}
