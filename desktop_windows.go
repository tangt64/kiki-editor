package main

import (
	"crypto/rand"
	"errors"
	"github.com/danieljoos/wincred"
	webview "github.com/jchv/go-webview2"
	"github.com/sqweek/dialog"
	"golang.org/x/sys/windows"
	"net"
	"net/http"
	"os"
	"runtime"
	"syscall"
	"time"
)

func desktopKey(save bool) error {
	endpoint := os.Getenv("KIKI_URL")
	if endpoint == "" {
		return errors.New("KIKI_URL 필요")
	}
	target := "KIKI Editor / " + endpoint
	if save {
		v := os.Getenv("KIKI_KEY")
		if v == "" {
			return errors.New("KIKI_KEY 필요")
		}
		c := wincred.NewGenericCredential(target)
		c.CredentialBlob = []byte(v)
		return c.Write()
	}
	if os.Getenv("KIKI_KEY") != "" {
		return nil
	}
	c, e := wincred.GetGenericCredential(target)
	if e != nil {
		return e
	}
	return os.Setenv("KIKI_KEY", string(c.CredentialBlob))
}
func runDesktop(path string, enabled bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var e error
	if path == "" {
		if dialog.Message("프로젝트 폴더를 여시겠습니까?\n아니요를 선택하면 파일을 엽니다.").Title("KIKI Editor").YesNo() {
			path, e = dialog.Directory().Browse()
		} else {
			path, e = dialog.File().Load()
		}
		if e != nil {
			return e
		}
	}
	p, e := newProject(path, false)
	if e != nil {
		return e
	}
	defer p.root.Close()
	p.client = "GUI"
	defer p.closeLinks()
	p.Tools = findTools(enabled && !p.ReadOnly)
	p.PythonSuite = p.suiteEnabled()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	host := l.Addr().String()
	key := rand.Text()
	srv := http.Server{Handler: handler(p, host, key), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(l)
	defer srv.Close()
	return desktopWindow("http://" + host + "/#" + key)
}
func desktopWindow(url string) error {
	return openWindow(url, nil)
}
func openWindow(url string, hook func(webview.WebView)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w := webview.NewWithOptions(webview.WebViewOptions{AutoFocus: true, WindowOptions: webview.WindowOptions{Title: "KIKI Editor", Width: 1380, Height: 824, Center: true}})
	if w == nil {
		return errors.New("WebView2 런타임을 확인하세요")
	}
	defer w.Destroy()
	lib := windows.NewLazySystemDLL("comctl32.dll")
	next := lib.NewProc("DefSubclassProc")
	cb := syscall.NewCallback(func(hwnd, msg, wp, lp, id, ref uintptr) uintptr {
		if msg == 16 && !dialog.Message("검토 중인 변경과 저장하지 않은 편집 내용은 사라집니다. 종료할까요?").Title("KIKI Editor").YesNo() {
			return 0
		}
		r, _, _ := next.Call(hwnd, msg, wp, lp)
		return r
	})
	if ok, _, e := lib.NewProc("SetWindowSubclass").Call(uintptr(w.Window()), cb, 1, 0); ok == 0 {
		return e
	}
	if hook != nil {
		hook(w)
	}
	w.Navigate(url)
	w.Run()
	return nil
}

func desktopStartupError(err error) {
	if errors.Is(err, dialog.Cancelled) {
		return
	}
	dialog.Message("%s", err).Title("KIKI Editor").Error()
}
