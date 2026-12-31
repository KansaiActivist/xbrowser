//go:build windows

package main

import (
	"strings"
	"unsafe"

	"github.com/lxn/win"
)

var (
	pAppendMenuW = user32b.NewProc("AppendMenuW")
	menuItems    []*menuItem
)

type menuItem struct {
	text    string
	hint    string
	icon    string
	sep     bool
	popup   bool
	checked bool
	dot     win.COLORREF
	hasDot  bool
	header  bool
	toggle  bool
	hicon   win.HICON
}

func appendItem(m win.HMENU, flags uint32, id uintptr, it *menuItem) {
	menuItems = append(menuItems, it)
	pAppendMenuW.Call(uintptr(m), uintptr(flags|win.MF_OWNERDRAW), id, uintptr(len(menuItems)))
}

func appendHeader(m win.HMENU, text string) {
	appendItem(m, win.MF_DISABLED, 0, &menuItem{text: truncateMenuText(text), header: true})
}

func truncateMenuText(s string) string {
	if r := []rune(s); len(r) > 36 {
		return string(r[:35]) + "…"
	}
	return s
}

func appendSeparator(m win.HMENU) {
	appendItem(m, win.MF_DISABLED, 0, &menuItem{sep: true})
}

func menuItemFromData(data uintptr) *menuItem {
	if data == 0 || int(data) > len(menuItems) {
		return nil
	}
	return menuItems[data-1]
}

type menuColors struct{ bg, text, sub, hover, sep win.COLORREF }

func currentMenuColors() menuColors {
	if effectivePreset() == "light" {
		return menuColors{rgb(0xFF, 0xFF, 0xFF), rgb(0x0F, 0x14, 0x19), rgb(0x53, 0x64, 0x71), rgb(0x0B, 0x6E, 0xB8), rgb(0xCF, 0xD9, 0xDE)}
	}
	return menuColors{rgb(0x1C, 0x21, 0x26), rgb(0xF7, 0xF9, 0xF9), rgb(0x8B, 0x98, 0xA5), rgb(0x0F, 0x78, 0xC4), rgb(0x3A, 0x42, 0x49)}
}

func menuFont() win.HFONT { return makeFont("Segoe UI", -sc(15), 600) }

func setMenuBackground(m win.HMENU, brush win.HBRUSH) {
	mi := win.MENUINFO{FMask: 0x00000002 | 0x80000000, HbrBack: brush}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	win.SetMenuInfo(m, &mi)
}

func measureMenuItem(hwnd win.HWND, mis *win.MEASUREITEMSTRUCT) {
	it := menuItemFromData(mis.ItemData)
	if it == nil {
		return
	}
	if it.sep {
		mis.ItemWidth, mis.ItemHeight = 1, uint32(sc(11))
		return
	}
	hdc := win.GetDC(hwnd)
	font := menuFont()
	old := win.SelectObject(hdc, win.HGDIOBJ(font))
	u, n := utf16(it.text)
	var size win.SIZE
	win.GetTextExtentPoint32(hdc, u, n, &size)
	win.SelectObject(hdc, old)
	win.DeleteObject(win.HGDIOBJ(font))
	win.ReleaseDC(hwnd, hdc)
	w := size.CX + sc(16) + sc(36) + sc(40)
	if it.hint != "" {
		w += sc(80)
	}
	if it.toggle {
		w += sc(48)
	}
	if w < sc(240) {
		w = sc(240)
	}
	if w > sc(400) {
		w = sc(400)
	}
	h := sc(44)
	if it.header {
		h = sc(30)
	}
	mis.ItemWidth, mis.ItemHeight = uint32(w), uint32(h)
}

func drawMenuItem(dis *win.DRAWITEMSTRUCT) {
	it := menuItemFromData(dis.ItemData)
	if it == nil {
		return
	}
	col := currentMenuColors()
	p := &painter{
		hdc:   dis.HDC,
		g:     newGdipGraphics(dis.HDC),
		fText: menuFont(),
		fIcon: makeFont(iconFace, -sc(16), win.FW_NORMAL),
		fZoom: makeFont("Segoe UI", -sc(12), 700),
	}
	p.fIconS = p.fIcon
	defer func() {
		p.release()
		win.DeleteObject(win.HGDIOBJ(p.fText))
		win.DeleteObject(win.HGDIOBJ(p.fIcon))
		win.DeleteObject(win.HGDIOBJ(p.fZoom))
	}()
	win.SetBkMode(dis.HDC, win.TRANSPARENT)
	r := dis.RcItem
	p.fill(r, col.bg)
	if it.sep {
		line := win.RECT{Left: r.Left + sc(12), Top: r.Top + (r.Bottom-r.Top)/2, Right: r.Right - sc(12), Bottom: r.Top + (r.Bottom-r.Top)/2 + 1}
		p.fill(line, col.sep)
		return
	}
	if it.header {
		p.text(win.RECT{Left: r.Left + sc(16), Top: r.Top, Right: r.Right - sc(16), Bottom: r.Bottom}, it.text, col.sub, p.fZoom, win.DT_LEFT|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)
		return
	}
	text, sub, accent := col.text, col.sub, rgb(0x1D, 0x9B, 0xF0)
	selected := dis.ItemState&win.ODS_SELECTED != 0
	if selected {
		text, sub = rgb(0xFF, 0xFF, 0xFF), rgb(0xFF, 0xFF, 0xFF)
		accent = text
		p.round(inset(r, sc(6), sc(2)), sc(8), col.hover)
	}
	iconBox := win.RECT{Left: r.Left + sc(16), Top: r.Top, Right: r.Left + sc(16) + sc(24), Bottom: r.Bottom}
	mid := r.Top + (r.Bottom-r.Top)/2
	switch {
	case it.hicon != 0:
		size := sc(20)
		win.DrawIconEx(dis.HDC, iconBox.Left+sc(2), mid-size/2, it.hicon, size, size, 0, 0, win.DI_NORMAL)
	case it.hasDot:
		d := sc(12)
		left, top := iconBox.Left+sc(6), mid-d/2
		if selected {
			p.round(win.RECT{Left: left - sc(2), Top: top - sc(2), Right: left + d + sc(2), Bottom: top + d + sc(2)}, d/2+sc(2), text)
		}
		p.round(win.RECT{Left: left, Top: top, Right: left + d, Bottom: top + d}, d/2, it.dot)
	case it.checked:
		p.icon(iconBox, "\uE73E", accent, false)
	case it.icon != "":
		p.icon(iconBox, it.icon, text, false)
	}
	right := r.Right - sc(18)
	switch {
	case it.popup:
		p.icon(win.RECT{Left: right - sc(20), Top: r.Top, Right: right, Bottom: r.Bottom}, "\uE76C", sub, false)
		right -= sc(28)
	case it.toggle:
		track := win.RECT{Left: right - sc(36), Top: mid - sc(10), Right: right, Bottom: mid + sc(10)}
		trackColor, knob := col.sep, col.text
		if it.checked {
			trackColor, knob = rgb(0x1D, 0x9B, 0xF0), rgb(0xFF, 0xFF, 0xFF)
		}
		if selected {
			p.round(win.RECT{Left: track.Left - 1, Top: track.Top - 1, Right: track.Right + 1, Bottom: track.Bottom + 1}, sc(11), text)
		}
		p.round(track, sc(10), trackColor)
		left := track.Left + sc(3)
		if it.checked {
			left = track.Right - sc(17)
		}
		p.round(win.RECT{Left: left, Top: track.Top + sc(3), Right: left + sc(14), Bottom: track.Bottom - sc(3)}, sc(7), knob)
		right = track.Left - sc(8)
	case it.checked && it.hasDot:
		p.icon(win.RECT{Left: right - sc(20), Top: r.Top, Right: right, Bottom: r.Bottom}, "\uE73E", accent, false)
		right -= sc(28)
	}
	if it.hint != "" {
		p.text(win.RECT{Left: iconBox.Right, Top: r.Top, Right: right, Bottom: r.Bottom}, it.hint, sub, p.fText, win.DT_RIGHT)
		right -= sc(72)
	}
	textR := win.RECT{Left: iconBox.Right + sc(12), Top: r.Top, Right: right, Bottom: r.Bottom}
	p.text(textR, it.text, text, p.fText, win.DT_LEFT|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)
	if it.popup {
		pExcludeClipRect.Call(uintptr(dis.HDC), uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom))
	}
}

const odtMenu = 1

const (
	idNewTab            = 1
	idCloseTab          = 2
	idZoomReset         = 3
	idSettings          = 4
	idStartPage         = 5
	idTranslate         = 6
	idProfileAdd        = 15
	idProfileNewBase    = 300
	idProfileSwitchBase = 400
)

func themeChanged() { applyTheme(true) }

func showContextMenu(hwnd win.HWND, x, y int32) {
	zone, tabIdx := app.hitTest(x, y)
	var menuTab *Tab
	if tabIdx >= 0 && tabIdx < len(app.tabs.tabs) {
		menuTab = app.tabs.tabs[tabIdx]
	}

	var menus []win.HMENU
	newMenu := func() win.HMENU {
		mm := win.CreatePopupMenu()
		menus = append(menus, mm)
		return mm
	}
	menu := newMenu()
	brush := createSolidBrush(currentMenuColors().bg)
	menuItems = nil
	defer func() {
		for _, mm := range menus {
			win.DestroyMenu(mm)
		}
		win.DeleteObject(win.HGDIOBJ(brush))
		menuItems = nil
	}()

	onTab := zone == zoneTab || zone == zoneTabClose
	if onTab {
		appendHeader(menu, menuTab.title)
	}
	appendItem(menu, win.MF_STRING, idNewTab, &menuItem{text: T("menu_new_tab"), hint: "Ctrl+T", icon: "\uE710"})

	profiles := allProfiles()
	newTabProfiles := newMenu()
	for i, p := range profiles {
		it := &menuItem{text: profileMenuLabel(p)}
		it.dot, it.hasDot = profileColor(p)
		appendItem(newTabProfiles, win.MF_STRING, uintptr(idProfileNewBase+i), it)
	}
	appendSeparator(newTabProfiles)
	appendItem(newTabProfiles, win.MF_STRING, idProfileAdd, &menuItem{text: T("menu_profile_add"), icon: "\uE710"})
	appendItem(menu, win.MF_POPUP, uintptr(newTabProfiles), &menuItem{text: T("menu_profile_new"), icon: "\uE77B", popup: true})

	if onTab {
		appendItem(menu, win.MF_STRING, idCloseTab, &menuItem{text: T("menu_close_tab"), hint: "Ctrl+W", icon: "\uE711"})
	}
	if (zone == zoneTab || zone == zoneTabClose) && app.tabs.tabs[tabIdx].kind != kindSettings {
		switchMenu := newMenu()
		curID := profileID(app.tabs.tabs[tabIdx].profile)
		for i, p := range profiles {
			it := &menuItem{text: profileMenuLabel(p), checked: strings.EqualFold(p, curID)}
			it.dot, it.hasDot = profileColor(p)
			appendItem(switchMenu, win.MF_STRING, uintptr(idProfileSwitchBase+i), it)
		}
		appendItem(menu, win.MF_POPUP, uintptr(switchMenu), &menuItem{text: T("menu_tab_profile", profileMenuLabel(curID)), icon: "\uE77B", popup: true})
	}
	if t := app.tabs.Active(); t.kind == kindWeb && t.selection != "" {
		appendItem(menu, win.MF_STRING, idTranslate, &menuItem{text: T("menu_translate"), icon: "\uE774"})
	}
	appendSeparator(menu)

	appendItem(menu, win.MF_STRING, idSettings, &menuItem{text: T("menu_settings"), hint: "Ctrl+,", icon: "\uE713"})
	appendItem(menu, win.MF_STRING, idStartPage, &menuItem{text: T("menu_start"), icon: "\uE80F"})
	appendItem(menu, win.MF_STRING, idZoomReset, &menuItem{text: T("menu_zoom_reset"), hint: "Ctrl+0"})
	for _, mm := range menus {
		setMenuBackground(mm, brush)
	}

	pt := win.POINT{X: x, Y: y}
	win.ClientToScreen(hwnd, &pt)
	win.SetForegroundWindow(hwnd)
	setTooltip("")
	if onTab {
		app.menuTab = menuTab
		repaintBar()
	}
	cmd := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON, pt.X, pt.Y, 0, hwnd, nil)
	win.PostMessage(hwnd, win.WM_NULL, 0, 0)
	app.menuTab = nil

	app.hovered, app.hoverTab = zoneNone, -1
	invalidateBar()

	switch {
	case cmd == idNewTab:
		app.tabs.AddTab(newTabURL(), app.tabs.Active().profile)
		app.layout()
	case cmd == idCloseTab:
		if i := app.tabs.indexOf(menuTab); i >= 0 {
			app.tabs.Close(i)
			if len(app.tabs.tabs) > 0 {
				app.layout()
			}
		}
	case cmd == idProfileAdd:
		if name, ok := showInputBox(hwnd, T("ib_title"), T("ib_prompt"), ""); ok {
			name = strings.TrimSpace(name)
			if name == "" {
				break
			}
			if key := validateNewProfile(name); key != "" {
				win.MessageBox(hwnd, mustUTF16(T(key, name)), mustUTF16("xbrowser"), win.MB_ICONINFORMATION)
				break
			}
			addProfile(name)
			app.tabs.AddTab(newTabURL(), name)
			app.layout()
		}
	case cmd >= idProfileNewBase && cmd < idProfileNewBase+100:
		if i := int(cmd - idProfileNewBase); i < len(profiles) {
			p := profiles[i]
			if p == "Default" {
				p = ""
			}
			app.tabs.AddTab(newTabURL(), p)
			app.layout()
		}
	case cmd >= idProfileSwitchBase && cmd < idProfileSwitchBase+100:
		if i := int(cmd - idProfileSwitchBase); i < len(profiles) && tabIdx >= 0 {
			p := profiles[i]
			if p == "Default" {
				p = ""
			}
			if ti := app.tabs.indexOf(menuTab); ti >= 0 {
				app.tabs.SwitchTabProfile(ti, p)
				app.layout()
			}
		}
	case cmd == idTranslate:
		app.tabs.Active().translateSelection()
	case cmd == idZoomReset:
		app.tabs.ZoomReset()
	case cmd == idSettings:
		app.tabs.OpenSettings()
		app.layout()
	case cmd == idStartPage:
		app.tabs.AddTab(startURL, app.tabs.Active().profile)
		app.layout()
	}
}
