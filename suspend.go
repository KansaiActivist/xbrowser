//go:build windows

package main

import (
	"time"
	"unsafe"

	"github.com/lxn/win"
)

const (
	slotTrySuspend = 68
	slotResume     = 69

	trimTimerID    = 0x5842
	trimTimerEvery = 60 * 1000
	suspendAfter   = 3 * time.Minute

	suspendAfterMinimized = 30 * time.Second
)

type suspendCall struct {
	tab *Tab
	obj uintptr
}

func newSuspendHandler(t *Tab) uintptr {
	sc := &suspendCall{tab: t}
	o := &comObject{vtbl: comVtblInit()}
	o.fn = func(errCode, isSuccessful uintptr) uintptr {
		defer func() {
			o.pin.Unpin()
			delete(comObjects, sc.obj)
		}()
		t.suspendPending = false
		if t.closed || t.wv == 0 {
			return 0
		}
		if int32(errCode) >= 0 && int32(isSuccessful) != 0 {
			if t.hiddenAt.IsZero() {
				comCall(t.wv, slotResume)
				return 0
			}
			t.suspended = true
			debugLog("非表示タブを一時停止 title=%s", t.title)
		} else {
			t.hiddenAt = time.Now()
		}
		return 0
	}
	o.pin.Pin(o)
	sc.obj = uintptr(unsafe.Pointer(o))
	comObjects[sc.obj] = o
	return sc.obj
}

func startTrimTimer(hwnd win.HWND) {
	win.SetTimer(hwnd, trimTimerID, trimTimerEvery, 0)
}

func stopTrimTimer(hwnd win.HWND) {
	win.KillTimer(hwnd, trimTimerID)
}

func isMinimized(hwnd win.HWND) bool {
	return win.IsIconic(hwnd)
}

func (t *Tab) suspend() {
	if t.wv == 0 || t.suspended || t.suspendPending || t.kind != kindWeb {
		return
	}
	h := newSuspendHandler(t)
	t.suspendPending = true
	if hr := comCall(t.wv, slotTrySuspend, h); hr != 0 {
		t.suspendPending = false
		if o := comObjects[h]; o != nil {
			o.pin.Unpin()
		}
		delete(comObjects, h)
	}
}

func (t *Tab) resume() {
	t.hiddenAt = time.Time{}
	if t.wv == 0 || !t.suspended {
		return
	}
	t.suspended = false
	comCall(t.wv, slotResume)
}

func (m *TabManager) restartIdleClock() {
	now := time.Now()
	for i, t := range m.tabs {
		if i != m.active && !t.suspended && !t.hiddenAt.IsZero() {
			t.hiddenAt = now
		}
	}
}

func (m *TabManager) resumeAll() {
	for _, t := range m.tabs {
		if !t.closed {
			t.resume()
		}
	}
}

func (m *TabManager) trimHidden() {
	if !cfg.SuspendTabs {
		return
	}
	now := time.Now()
	idle := suspendAfter
	if isMinimized(app.hwnd) {
		idle = suspendAfterMinimized
	}
	for i, t := range m.tabs {
		if t.kind != kindWeb || !t.ready || t.closed || t.suspended || t.suspendPending {
			continue
		}
		if i == m.active && !isMinimized(app.hwnd) {
			continue
		}
		if t.hiddenAt.IsZero() {
			t.hiddenAt = now
			continue
		}
		if now.Sub(t.hiddenAt) >= idle {
			t.suspend()
		}
	}
}
