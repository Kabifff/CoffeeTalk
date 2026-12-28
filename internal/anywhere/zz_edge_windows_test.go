package anywhere

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func title(h uintptr) string {
	var b [512]uint16
	user32.NewProc("GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&b[0])), 512)
	return windows.UTF16ToString(b[:])
}

func TestZEdge(t *testing.T) {
	if os.Getenv("KP_SHOTS") == "" {
		t.Skip()
	}
	page := filepath.Join(t.TempDir(), "p.html")
	os.WriteFile(page, []byte(`<title>start</title><textarea id=a autofocus>teh cat</textarea><div id=b contenteditable>teh dog</div><script>
const show=()=>document.title='A['+a.value+'] B['+b.innerText+']';addEventListener('input',show);addEventListener('load',()=>{a.focus();a.select();show()});
addEventListener('keydown',e=>{if(e.key=='F2'){b.focus();getSelection().selectAllChildren(b)}})</script>`), 0o644)
	exe := `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`
	c := exec.Command(exe, "--app=file:///"+filepath.ToSlash(page), "--no-first-run", "--user-data-dir="+os.Getenv("KP_SHOTS")+"\\..\\edge")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Process.Kill()
	var w uintptr
	for range 200 {
		time.Sleep(100 * time.Millisecond)
		if h := foreground(); strings.HasPrefix(title(h), "A[") {
			w = h
			break
		}
	}
	if w == 0 {
		shot("edge-missing")
		t.Fatalf("no page: %q", title(foreground()))
	}
	time.Sleep(time.Second)
	openMic = func() *recorder {
		r := &recorder{quit: make(chan struct{}), done: make(chan struct{}), pcm: make([]byte, 5000), open: true, now: .09, top: .2}
		close(r.done)
		return r
	}
	b := &fakeBrain{said: "Hello æøå.\nTwo", rewrite: func(_ context.Context, s string) string { return strings.ReplaceAll(s, "teh", "the") }}
	m := New(b)
	m.Apply(Settings{On: true, Dictate: DefaultDictate, Rewrite: DefaultRewrite})
	defer m.Stop()
	fix := func() {
		hold(m.loop.rewrite, 100*time.Millisecond)
		waitFor(t, "menu", func() bool { return foreground() == m.loop.hwnd })
		time.Sleep(300 * time.Millisecond)
		send(key('F', 0), key('F', keyUp))
		time.Sleep(3 * time.Second)
		t.Logf("%q asked %q", title(w), b.asked)
	}
	fix()
	hold(m.loop.dictate, 600*time.Millisecond)
	time.Sleep(2 * time.Second)
	t.Logf("dictated: %q", title(w))
	send(key(0x71, 0), key(0x71, keyUp)) // F2
	time.Sleep(300 * time.Millisecond)
	fix()
	shot("edge")
	if got := title(w); !strings.Contains(got, "A[the catHello æøå.") || !strings.Contains(got, "B[the dog") {
		t.Errorf("%q", got)
	}
}
