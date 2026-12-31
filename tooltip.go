//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"github.com/lxn/win"
)

const (
	ttmActivate      = 0x0401
	ttmAddTool       = 0x0432
	ttmUpdateTipText = 0x0439
	ttfSubclass      = 0x0010
	ttsAlwaysTip     = 0x01
	ttsNoPrefix      = 0x02
	iccBarClasses    = 0x0004
)

var (
	tipHwnd win.HWND
	tipInfo win.TOOLINFO
	tipLast string
	tipBuf  []uint16
)

func createTooltip(parent win.HWND) {
	icc := win.INITCOMMONCONTROLSEX{DwICC: iccBarClasses}
	icc.DwSize = uint32(unsafe.Sizeof(icc))
	win.InitCommonControlsEx(&icc)
	tipHwnd = win.CreateWindowEx(win.WS_EX_TOPMOST, syscall.StringToUTF16Ptr("tooltips_class32"), nil,
		win.WS_POPUP|ttsAlwaysTip|ttsNoPrefix, 0, 0, 0, 0, parent, 0, win.GetModuleHandle(nil), nil)
	if tipHwnd == 0 {
		return
	}
	tipBuf = []uint16{0}
	tipInfo = win.TOOLINFO{UFlags: ttfSubclass, Hwnd: parent, UId: 1, Rect: win.RECT{Right: 32767, Bottom: 32767}, LpszText: &tipBuf[0]}
	tipInfo.CbSize = uint32(unsafe.Offsetof(tipInfo.LpReserved))
	win.SendMessage(tipHwnd, ttmAddTool, 0, uintptr(unsafe.Pointer(&tipInfo)))
}

func setTooltip(text string) {
	if tipHwnd == 0 || text == tipLast {
		return
	}
	tipLast = text
	win.SendMessage(tipHwnd, ttmActivate, 0, 0)
	if text == "" {
		return
	}
	buf, err := syscall.UTF16FromString(text)
	if err != nil {
		return
	}
	tipBuf = buf
	tipInfo.LpszText = &tipBuf[0]
	win.SendMessage(tipHwnd, ttmUpdateTipText, 0, uintptr(unsafe.Pointer(&tipInfo)))
	win.SendMessage(tipHwnd, ttmActivate, 1, 0)
}

func tooltipText(zone hitZone, idx int) string {
	switch zone {
	case zoneBack:
		return T("tip_back")
	case zoneForward:
		return T("tip_forward")
	case zoneReload:
		return T("menu_reload_key")
	case zoneNewTab:
		return T("menu_new_tab") + " (Ctrl+T)"
	case zoneMinimize:
		return T("tip_minimize")
	case zoneMaximize:
		if isMaximized(app.hwnd) {
			return T("tip_restore")
		}
		return T("tip_maximize")
	case zoneClose:
		return T("tip_close")
	case zoneTab:
		if idx >= 0 && idx < len(app.tabs.tabs) {
			t := app.tabs.tabs[idx]
			return t.title + " - " + profileMenuLabel(profileID(t.profile))
		}
	case zoneTabClose:
		return T("menu_close_tab") + " (Ctrl+W)"
	case zoneZoomOut:
		return T("tip_zoom_out") + " (Ctrl+-)"
	case zoneZoomLabel:
		return T("menu_zoom_reset") + " (Ctrl+0)"
	case zoneZoomIn:
		return T("tip_zoom_in") + " (Ctrl++)"
	case zoneTheme:
		return T("tip_theme") + " (Ctrl+Shift+D)"
	case zoneSettings:
		return T("menu_settings") + " (Ctrl+,)"
	case zoneAddress:
		return T("tip_address") + " (Ctrl+L)"
	case zoneExt:
		if idx == app.extSlots()-1 {
			return T("tip_extensions")
		}
		if idx >= 0 && idx < len(extShown) {
			return extShown[idx].name
		}
	}
	return ""
}
