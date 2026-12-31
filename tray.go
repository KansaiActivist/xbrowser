//go:build windows

package main

import (
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
)

const (
	wmShowApp  = win.WM_APP + 2
	wmTrayIcon = win.WM_APP + 3
	trayIconID = 1

	idTrayOpen = 1
	idTrayQuit = 2
)

var (
	trayHidden bool
	trayIcon   win.HICON

	procRegisterWindowMessage = user32b.NewProc("RegisterWindowMessageW")
	procSetWorkingSet         = kernel32b.NewProc("SetProcessWorkingSetSize")
	procGetCurrentProcess     = kernel32b.NewProc("GetCurrentProcess")
	taskbarCreatedMsg         uint32
)

func registerTaskbarCreated() {
	r, _, _ := procRegisterWindowMessage.Call(uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("TaskbarCreated"))))
	taskbarCreatedMsg = uint32(r)
}

func trayData() win.NOTIFYICONDATA {
	nid := win.NOTIFYICONDATA{HWnd: app.hwnd, UID: trayIconID}
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	return nid
}

func addTrayIcon() bool {
	nid := trayData()
	nid.UFlags = win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP
	nid.UCallbackMessage = wmTrayIcon
	nid.HIcon = trayIcon
	copy(nid.SzTip[:len(nid.SzTip)-1], syscall.StringToUTF16("XBrowser"))
	return win.Shell_NotifyIcon(win.NIM_ADD, &nid)
}

func removeTrayIcon() {
	if app == nil {
		return
	}
	nid := trayData()
	win.Shell_NotifyIcon(win.NIM_DELETE, &nid)
}

func (c *ChromeWindow) requestClose() {
	if !cfg.Tray {
		win.DestroyWindow(c.hwnd)
		return
	}
	c.hideToTray()
}

// WebView2は破棄せず一時停止にとどめる(破棄と作り直しは強制終了や固まりの原因になる)
func (c *ChromeWindow) hideToTray() {
	m := c.tabs
	if trayHidden || m.embedding {
		return
	}
	if !addTrayIcon() {
		debugLog("通知領域にアイコンを追加できないため最小化します")
		win.ShowWindow(c.hwnd, win.SW_MINIMIZE)
		return
	}
	trayHidden = true
	debugLog("常駐を開始します tabs=%d", len(m.tabs))
	setTooltip("")
	win.ShowWindow(c.hwnd, win.SW_HIDE)

	closeExtWindow()
	for len(extWebs) > 0 {
		extWebs[0].close()
	}
	extQueue = nil

	for _, t := range m.tabs {
		win.ShowWindow(t.hwnd, win.SW_HIDE)
		if t.ready {
			_ = t.chromium.Hide()
			t.hiddenAt = time.Now()
			t.suspend()
		}
	}
	m.windowTitle = ""
	discordSetTitle("")

	releaseBackBuffer()
	process, _, _ := procGetCurrentProcess.Call()
	procSetWorkingSet.Call(process, ^uintptr(0), ^uintptr(0))
	debugLog("常駐に移行しました")
}

func (c *ChromeWindow) restoreFromTray() {
	if !trayHidden {
		bringToFront(c.hwnd)
		return
	}
	debugLog("常駐から復帰します")
	trayHidden = false
	removeTrayIcon()
	win.ShowWindow(c.hwnd, win.SW_SHOW)
	bringToFront(c.hwnd)

	m := c.tabs
	if !cfg.SuspendTabs {
		m.resumeAll()
	}
	if len(m.tabs) == 0 {
		m.AddTab(newTabURL(), "")
	} else {
		m.Switch(m.active)
	}
	c.layout()
	repaintBar()
	openPendingTabs()
	debugLog("常駐からの復帰が完了しました tabs=%d", len(m.tabs))
}

func showTrayMenu() {
	menu := win.CreatePopupMenu()
	brush := createSolidBrush(currentMenuColors().bg)
	menuItems = nil
	defer func() {
		win.DestroyMenu(menu)
		win.DeleteObject(win.HGDIOBJ(brush))
		menuItems = nil
	}()
	appendItem(menu, win.MF_STRING, idTrayOpen, &menuItem{text: T("tray_open"), icon: "\uE8A7"})
	appendSeparator(menu)
	appendItem(menu, win.MF_STRING, idTrayQuit, &menuItem{text: T("tray_quit"), icon: "\uE7E8"})
	setMenuBackground(menu, brush)

	var pt win.POINT
	win.GetCursorPos(&pt)
	win.SetForegroundWindow(app.hwnd)
	cmd := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON|win.TPM_BOTTOMALIGN, pt.X, pt.Y, 0, app.hwnd, nil)
	win.PostMessage(app.hwnd, win.WM_NULL, 0, 0)
	switch cmd {
	case idTrayOpen:
		win.PostMessage(app.hwnd, wmShowApp, 0, 0)
	case idTrayQuit:
		win.DestroyWindow(app.hwnd)
	}
}
