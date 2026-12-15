package main

import (
	webview "github.com/jchv/go-webview2"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestNativeDesktop(t *testing.T) {
	if os.Getenv("KIKI_TEST_DESKTOP") == "" {
		t.Skip()
	}
	p := devProject(t)
	p.Tools = findTools(false)
	t.Setenv("PATH", os.Getenv("SystemRoot")+"\\System32")
	if e := p.act(command{Action: "edit", Changes: []change{{"main.go", code, code + "// 검토 확인\n"}}}); e != nil {
		t.Fatal(e)
	}
	s := httptest.NewUnstartedServer(nil)
	s.Config.Handler = handler(p, s.Listener.Addr().String(), "desktop-test")
	s.Start()
	defer s.Close()
	result := make(chan string, 1)
	e := openWindow(s.URL+"/#desktop-test", func(w webview.WebView) {
		w.Bind("desktopReady", func(title string) {
			select {
			case result <- title:
			default:
			}
			w.Dispatch(w.Terminate)
		})
		w.Init(`window.addEventListener('load',()=>{
      const steps=['포함','최종 확인','승인 후 저장'];
      const timer=setInterval(()=>{
        if(!document.querySelector('.cm-editor')||!document.querySelector('.audit'))return;
        if(!steps.length){
          if(document.body.innerText.includes('파일 저장 완료')){clearInterval(timer);window.desktopReady("KIKI")}
          return
        }
        const b=Array.from(document.querySelectorAll('.actions button')).find(b=>b.innerText.trim()===steps[0]&&!b.disabled)
        if(!b)return
        const r=b.getBoundingClientRect()
        if(r.left<0||r.right>innerWidth||r.bottom>innerHeight||b.scrollWidth>b.clientWidth+1){clearInterval(timer);window.desktopReady('clipped');return}
        b.click();steps.shift()
      },180)
    })`)
		timer := time.AfterFunc(15*time.Second, func() { w.Dispatch(w.Terminate) })
		t.Cleanup(func() { timer.Stop() })
	})
	if e != nil {
		t.Fatal(e)
	}
	select {
	case text := <-result:
		if !strings.Contains(text, "KIKI") {
			t.Fatal(text)
		}
		if saved, e := p.read("main.go"); e != nil || saved != code+"// 검토 확인\n" {
			t.Fatal("incorrect desktop save")
		}
	default:
		t.Fatal("WebView2 did not render")
	}
}
