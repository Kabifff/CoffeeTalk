// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package anywhere

import (
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pWaveInOpen      = winmm.NewProc("waveInOpen")
	pWaveInPrepare   = winmm.NewProc("waveInPrepareHeader")
	pWaveInUnprepare = winmm.NewProc("waveInUnprepareHeader")
	pWaveInAdd       = winmm.NewProc("waveInAddBuffer")
	pWaveInStart     = winmm.NewProc("waveInStart")
	pWaveInReset     = winmm.NewProc("waveInReset")
	pWaveInClose     = winmm.NewProc("waveInClose")
)

type waveFormat struct {
	tag, channels           uint16
	perSecond, bytesPerSec  uint32
	blockAlign, bits, extra uint16
}

type waveHeader struct {
	data           uintptr
	size, recorded uint32
	user           uintptr
	flags, loops   uint32
	next, reserved uintptr
}

const (
	waveBuffers = 8
	waveBuffer  = sampleRate * 2 * 50 / 1000 // 50 ms
	waveDone    = 1
)

// recorder records the usual microphone until it's stopped.
type recorder struct {
	mu   sync.Mutex
	pcm  []byte
	now  float64 // how loud it is
	top  float64 // the loudest so far
	open bool
	err  error
	quit chan struct{}
	done chan struct{}
	once sync.Once
}

// openMic is record, except in tests.
var openMic = record

func record() *recorder {
	r := &recorder{quit: make(chan struct{}), done: make(chan struct{})}
	go r.run()
	return r
}

// state says whether it's recording yet, how loud it is, and what went wrong.
func (r *recorder) state() (open bool, loud float64, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.open, r.now, r.err
}

// stop closes the microphone and returns the sound, and whether anything could be heard in it.
func (r *recorder) stop() (pcm []byte, heard bool, err error) {
	r.once.Do(func() { close(r.quit) })
	<-r.done
	return r.pcm, r.top >= quietest, r.err
}

func (r *recorder) run() {
	defer close(r.done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := r.listen(); err != nil {
		r.mu.Lock()
		r.err = err
		r.mu.Unlock()
	}
}

func (r *recorder) listen() error {
	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(event)
	f := waveFormat{tag: 1, channels: 1, perSecond: sampleRate, bytesPerSec: sampleRate * 2, blockAlign: 2, bits: 16}
	var dev uintptr
	// WAVE_MAPPER (the usual microphone), telling us with an event.
	if code, _, _ := pWaveInOpen.Call(uintptr(unsafe.Pointer(&dev)), 0xFFFFFFFF, uintptr(unsafe.Pointer(&f)), uintptr(event), 0, 0x00050000); code != 0 {
		if code == 2 || code == 6 {
			return errors.New("Windows can't find a microphone")
		}
		return errors.New("the microphone couldn't be opened. Check Windows Settings → Privacy → Microphone")
	}
	defer pWaveInClose.Call(dev)
	// The sound card writes here while Go does other things, so it's Windows' memory, not Go's.
	const hdr = unsafe.Sizeof(waveHeader{})
	mem, err := windows.VirtualAlloc(0, waveBuffers*(hdr+waveBuffer), windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
	if err != nil {
		return err
	}
	defer windows.VirtualFree(mem, 0, windows.MEM_RELEASE)
	headers := unsafe.Slice((*waveHeader)(at(mem)), waveBuffers)
	defer func() {
		pWaveInReset.Call(dev)
		for i := range headers {
			pWaveInUnprepare.Call(dev, mem+uintptr(i)*hdr, hdr)
		}
	}()
	for i := range headers {
		headers[i] = waveHeader{data: mem + waveBuffers*hdr + uintptr(i)*waveBuffer, size: waveBuffer}
		pWaveInPrepare.Call(dev, mem+uintptr(i)*hdr, hdr)
		pWaveInAdd.Call(dev, mem+uintptr(i)*hdr, hdr)
	}
	if code, _, _ := pWaveInStart.Call(dev); code != 0 {
		return errors.New("the microphone didn't start")
	}
	r.mu.Lock()
	r.open = true
	r.mu.Unlock()
	next := 0 // buffers fill in order
	for {
		stopping := false
		select {
		case <-r.quit:
			stopping = true
			pWaveInReset.Call(dev) // hands over the buffer it was filling
		default:
			_, _ = windows.WaitForSingleObject(event, 100)
		}
		for range waveBuffers {
			h := &headers[next]
			if h.flags&waveDone == 0 {
				break
			}
			r.add(unsafe.Slice((*byte)(at(h.data)), min(h.recorded, waveBuffer)))
			if stopping {
				h.flags &^= waveDone
			} else {
				pWaveInAdd.Call(dev, mem+uintptr(next)*hdr, hdr)
			}
			next = (next + 1) % waveBuffers
		}
		if stopping {
			return nil
		}
	}
}

func (r *recorder) add(b []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pcm = append(r.pcm, b...)
	r.now = level(b)
	r.top = max(r.top, r.now)
}
