//go:build windows

package main

import (
	"net/url"
	"strings"
	u16 "unicode/utf16"
	"unsafe"

	"github.com/lxn/win"
)

const (
	copyDataOpenURL = 0x58425531
	maxOpenTabs     = 40
	maxPendingTabs  = 8
	asfwAny         = ^uintptr(0)
)

type copyDataStruct struct {
	DwData uintptr
	CbData uint32
	LpData uintptr
}

type pendingTab struct {
	url, profile string
	reuse        bool
}

var (
	pendingTabs []pendingTab
	startupURL  string

	pAllowSetForegroundWindow = user32b.NewProc("AllowSetForegroundWindow")
)

func normalizeXURL(arg string) (string, bool) {
	arg = strings.TrimSpace(arg)
	if arg == "" || len(arg) > maxExternalURLLen {
		return "", false
	}
	if !strings.Contains(arg, "://") {
		arg = "https://" + arg
	}
	if strings.HasPrefix(strings.ToLower(arg), "http://") {
		arg = "https://" + arg[len("http://"):]
	}
	if !isXURL(arg) {
		return "", false
	}
	return arg, true
}

func urlFromArgs(args []string) string {
	for _, a := range args {
		if u, ok := shareURLFromProtocol(a); ok {
			return u
		}
		if u, ok := normalizeXURL(a); ok {
			return u
		}
	}
	return ""
}

var appReady bool

func isComposeURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !hostMatches(u.Hostname(), allowedHostSuffixes) {
		return false
	}
	return u.Path == "/intent/post" || u.Path == "/intent/tweet"
}

func (m *TabManager) showInActiveTab(target string) bool {
	t := m.Active()
	if t == nil || !t.ready || t.closed {
		return false
	}
	t.resume()
	if t.kind != kindWeb {
		t.navigateWeb(target)
	} else {
		t.url = target
		t.chromium.Navigate(target)
	}
	refreshAddress(true)
	invalidateBar()
	t.chromium.Focus()
	return true
}

func deferOpenTab(url, profile string) {
	if len(pendingTabs) < maxPendingTabs {
		pendingTabs = append(pendingTabs, pendingTab{url: url, profile: profile})
	}
}

func queueOpenTab(url, profile string) {
	queueTab(pendingTab{url: url, profile: profile})
}

func queueTab(p pendingTab) {
	if len(pendingTabs) >= maxPendingTabs {
		return
	}
	pendingTabs = append(pendingTabs, p)
	if appReady {
		win.PostMessage(app.hwnd, wmAppAction, actOpenTabs, 0)
	}
}

func openPendingTabs() {
	if !appReady || app.tabs.embedding || trayHidden {
		return
	}
	list := pendingTabs
	pendingTabs = nil
	for _, p := range list {
		if p.reuse && app.tabs.showInActiveTab(p.url) {
			continue
		}
		if len(app.tabs.tabs) >= maxOpenTabs {
			continue
		}
		app.tabs.AddTab(p.url, p.profile)
	}
}

func bringToFront(hwnd win.HWND) {
	if !win.IsWindowVisible(hwnd) {
		win.PostMessage(hwnd, wmShowApp, 0, 0)
		return
	}
	if win.IsIconic(hwnd) {
		win.ShowWindow(hwnd, win.SW_RESTORE)
	}
	win.SetForegroundWindow(hwnd)
}

func sendURLToRunning(existing win.HWND, url string) {
	u := u16.Encode([]rune(url))
	if len(u) == 0 {
		return
	}
	pAllowSetForegroundWindow.Call(asfwAny)
	cds := copyDataStruct{DwData: copyDataOpenURL, CbData: uint32(len(u) * 2), LpData: uintptr(unsafe.Pointer(&u[0]))}
	win.SendMessage(existing, win.WM_COPYDATA, 0, uintptr(unsafe.Pointer(&cds)))
}

func handleCopyData(lParam uintptr) {
	cds := (*copyDataStruct)(unsafe.Pointer(lParam))
	if cds == nil || cds.DwData != copyDataOpenURL || cds.CbData == 0 || cds.CbData > maxExternalURLLen*2 || cds.CbData%2 != 0 {
		return
	}
	n := int(cds.CbData / 2)
	u := make([]uint16, n)
	copy(u, unsafe.Slice((*uint16)(unsafe.Pointer(cds.LpData)), n))
	target, ok := normalizeXURL(string(u16.Decode(u)))
	if !ok {
		return
	}
	profile := ""
	if app != nil && app.tabs != nil {
		if t := app.tabs.Active(); t != nil {
			profile = t.profile
		}
	}
	queueTab(pendingTab{url: target, profile: profile, reuse: isComposeURL(target)})
	if app != nil && appReady {
		bringToFront(app.hwnd)
	}
}
