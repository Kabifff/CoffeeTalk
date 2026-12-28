package anywhere

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"
	"unsafe"
)

func shot(name string) {
	w, _, _ := user32.NewProc("GetSystemMetrics").Call(0)
	h, _, _ := user32.NewProc("GetSystemMetrics").Call(1)
	dc, _, _ := pGetDC.Call(0)
	mem, _, _ := pCreateCompatibleDC.Call(dc)
	bm, _, _ := pCreateCompatibleBM.Call(dc, w, h)
	pSelectObject.Call(mem, bm)
	pBitBlt.Call(mem, 0, 0, w, h, dc, 0, 0, 0x40CC0020)
	hdr := [10]int32{40, int32(w), -int32(h), 1 | 32<<16}
	px := make([]byte, w*h*4)
	gdi32.NewProc("GetDIBits").Call(mem, bm, 0, h, uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&hdr)), 0)
	im := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	for i := 0; i < len(px); i += 4 {
		im.Set(i/4%int(w), i/4/int(w), color.RGBA{px[i+2], px[i+1], px[i], 255})
	}
	f, _ := os.Create(os.Getenv("KP_SHOTS") + "/" + name + ".png")
	png.Encode(f, im)
	f.Close()
}

func TestZShots(t *testing.T) {
	if os.Getenv("KP_SHOTS") == "" {
		t.Skip()
	}
	box := textBox(t, "x")
	toFront(box)
	setBox(box, "teh cat sat on teh mat")
	openMic = func() *recorder {
		r := &recorder{quit: make(chan struct{}), done: make(chan struct{}), pcm: make([]byte, 5000), open: true, now: .09}
		close(r.done)
		return r
	}
	m := New(&fakeBrain{said: "x"})
	t.Log(m.Apply(Settings{On: true, Dictate: DefaultDictate, Rewrite: DefaultRewrite}))
	defer m.Stop()
	go hold(m.loop.dictate, time.Second)
	time.Sleep(700 * time.Millisecond)
	shot("listening")
	time.Sleep(2 * time.Second)
	shot("nothing-heard")
	toFront(box)
	go hold(m.loop.rewrite, 100*time.Millisecond)
	time.Sleep(2 * time.Second)
	shot("menu")
	send(key(vkEscape, 0), key(vkEscape, keyUp))
}
