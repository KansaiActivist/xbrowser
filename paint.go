//go:build windows

package main

import (
	"fmt"
	"syscall"

	"github.com/lxn/win"
)

func rgb(r, g, b byte) win.COLORREF {
	return win.COLORREF(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}

const iconFace = "Segoe MDL2 Assets"

func makeFont(face string, height int32, weight int32) win.HFONT {
	var lf win.LOGFONT
	lf.LfHeight = height
	lf.LfWeight = weight
	lf.LfCharSet = 1
	lf.LfQuality = 5
	u := syscall.StringToUTF16(face)
	for i := 0; i < len(u) && i < len(lf.LfFaceName)-1; i++ {
		lf.LfFaceName[i] = u[i]
	}
	return win.CreateFontIndirect(&lf)
}

type painter struct {
	hdc                                            win.HDC
	g                                              uintptr
	fText, fTextBold, fIcon, fIconS, fZoom, fBadge win.HFONT
}

type fontSet struct {
	scale                                          int32
	fText, fTextBold, fIcon, fIconS, fZoom, fBadge win.HFONT
}

var (
	fonts      fontSet
	brushCache = map[win.COLORREF]win.HBRUSH{}

	bbDC  win.HDC
	bbBmp win.HBITMAP
	bbOld win.HGDIOBJ
	bbW   int32
	bbH   int32
)

const maxBrushCache = 64

func cachedBrush(col win.COLORREF) win.HBRUSH {
	if b, ok := brushCache[col]; ok {
		return b
	}
	if len(brushCache) >= maxBrushCache {
		for c, b := range brushCache {
			win.DeleteObject(win.HGDIOBJ(b))
			delete(brushCache, c)
		}
	}
	b := createSolidBrush(col)
	brushCache[col] = b
	return b
}

func ensureFonts() {
	if fonts.fText != 0 && fonts.scale == barScale {
		return
	}
	for _, f := range []win.HFONT{fonts.fText, fonts.fTextBold, fonts.fIcon, fonts.fIconS, fonts.fZoom, fonts.fBadge} {
		if f != 0 {
			win.DeleteObject(win.HGDIOBJ(f))
		}
	}
	fonts = fontSet{
		scale:     barScale,
		fText:     makeFont("Segoe UI", -sc(15), win.FW_NORMAL),
		fTextBold: makeFont("Segoe UI", -sc(15), 600),
		fIcon:     makeFont(iconFace, -sc(14), win.FW_NORMAL),
		fIconS:    makeFont(iconFace, -sc(10), win.FW_NORMAL),
		fZoom:     makeFont("Segoe UI", -sc(13), 600),
		fBadge:    makeFont("Segoe UI", -sc(11), 700),
	}
}

func ensureBackBuffer(hdc win.HDC, w, h int32) bool {
	if bbDC != 0 && bbW == w && bbH == h {
		return true
	}
	releaseBackBuffer()
	dc := win.CreateCompatibleDC(hdc)
	if dc == 0 {
		return false
	}
	bmp := win.CreateCompatibleBitmap(hdc, w, h)
	if bmp == 0 {
		win.DeleteDC(dc)
		return false
	}
	bbOld = win.SelectObject(dc, win.HGDIOBJ(bmp))
	win.SetBkMode(dc, win.TRANSPARENT)
	bbDC, bbBmp, bbW, bbH = dc, bmp, w, h
	return true
}

func releaseBackBuffer() {
	if bbDC == 0 {
		return
	}
	win.SelectObject(bbDC, bbOld)
	win.DeleteObject(win.HGDIOBJ(bbBmp))
	win.DeleteDC(bbDC)
	bbDC, bbBmp, bbOld, bbW, bbH = 0, 0, 0, 0, 0
}

func (p *painter) fill(r win.RECT, col win.COLORREF) {
	winFillRect(p.hdc, &r, cachedBrush(col))
}

func (p *painter) round(r win.RECT, radius int32, col win.COLORREF) {
	if fillRoundRectAA(p.g, r, radius, col) {
		return
	}
	brush := cachedBrush(col)
	oldB := win.SelectObject(p.hdc, win.HGDIOBJ(brush))
	oldP := win.SelectObject(p.hdc, win.GetStockObject(win.NULL_PEN))
	win.RoundRect(p.hdc, r.Left, r.Top, r.Right+1, r.Bottom+1, radius*2, radius*2)
	win.SelectObject(p.hdc, oldP)
	win.SelectObject(p.hdc, oldB)
}

func (p *painter) text(r win.RECT, s string, col win.COLORREF, font win.HFONT, flags uint32) {
	old := win.SelectObject(p.hdc, win.HGDIOBJ(font))
	win.SetTextColor(p.hdc, col)
	rc := r
	u, n := utf16(s)
	winDrawText(p.hdc, u, n, &rc, win.DT_SINGLELINE|win.DT_VCENTER|flags)
	win.SelectObject(p.hdc, old)
}

func (p *painter) icon(r win.RECT, glyph string, col win.COLORREF, small bool) {
	f := p.fIcon
	if small {
		f = p.fIconS
	}
	p.text(r, glyph, col, f, win.DT_CENTER)
}

func utf16(s string) (*uint16, int32) {
	u := syscall.StringToUTF16(s)
	return &u[0], int32(len(u) - 1)
}

func inset(r win.RECT, dx, dy int32) win.RECT {
	return win.RECT{Left: r.Left + dx, Top: r.Top + dy, Right: r.Right - dx, Bottom: r.Bottom - dy}
}

func paintChrome(hwnd win.HWND) {
	var ps win.PAINTSTRUCT
	hdc := win.BeginPaint(hwnd, &ps)
	defer win.EndPaint(hwnd, &ps)

	var client win.RECT
	win.GetClientRect(hwnd, &client)
	w, h := client.Right-client.Left, chromeH
	if w <= 0 || h <= 0 {
		return
	}

	if !ensureBackBuffer(hdc, w, h) {
		return
	}
	ensureFonts()
	mem := bbDC

	p := &painter{
		hdc:       mem,
		g:         newGdipGraphics(mem),
		fText:     fonts.fText,
		fTextBold: fonts.fTextBold,
		fIcon:     fonts.fIcon,
		fIconS:    fonts.fIconS,
		fZoom:     fonts.fZoom,
		fBadge:    fonts.fBadge,
	}
	defer p.release()

	p.fill(win.RECT{Left: 0, Top: 0, Right: w, Bottom: h}, palette.bar)
	p.drawNav()
	p.drawAddress()
	p.drawTabs()
	p.fill(win.RECT{Left: app.newTabBtnRect().Left, Top: tabsTop, Right: w, Bottom: tabsTop + titleBarH}, palette.bar)
	p.drawNewTab()
	p.drawZoom()
	p.drawTheme()
	p.drawSettings()
	p.drawExtensions()
	p.drawWindowButtons()

	win.BitBlt(hdc, 0, 0, w, h, mem, 0, 0, win.SRCCOPY)
}

func (p *painter) release() {
	freeGdipGraphics(p.g)
}

func (p *painter) hoverPill(zone hitZone, r win.RECT) {
	if app.hovered == zone {
		p.round(r, palette.radius, palette.buttonHover)
	}
}

func (p *painter) drawNav() {
	items := []struct {
		z hitZone
		g string
	}{{zoneBack, "\uE72B"}, {zoneForward, "\uE72A"}, {zoneReload, "\uE72C"}}
	for _, it := range items {
		slot := app.navButtonRect(it.z)
		pill := inset(slot, sc(3), sc(8))
		p.hoverPill(it.z, pill)
		p.icon(slot, it.g, palette.icon, false)
	}
}

func (p *painter) drawAddress() {
	r := app.addressRect()
	p.round(r, (r.Bottom-r.Top)/2, addrPillColor())
	p.icon(win.RECT{Left: r.Left + sc(6), Top: r.Top, Right: r.Left + sc(36), Bottom: r.Bottom}, "\uE774", palette.tabTextInactive, true)
}

func (p *painter) drawTheme() {
	slot := app.themeRect()
	p.hoverPill(zoneTheme, inset(slot, sc(3), sc(8)))
	glyph := "\uE708"
	if effectivePreset() == "dark" {
		glyph = "\uE706"
	}
	p.icon(slot, glyph, palette.icon, false)
}

func (p *painter) badge(r win.RECT, n int) {
	p.round(r, (r.Bottom-r.Top)/2, rgb(0xF4, 0x21, 0x2E))
	p.text(r, badgeText(n), rgb(0xFF, 0xFF, 0xFF), p.fBadge, win.DT_CENTER)
}

func badgeText(n int) string {
	if n > 99 {
		return "99+"
	}
	return fmt.Sprintf("%d", n)
}

func badgeWidth(n int) int32 {
	if n > 99 {
		return sc(30)
	}
	if n > 9 {
		return sc(24)
	}
	return sc(18)
}

func (p *painter) drawNewTab() {
	slot := app.newTabBtnRect()
	p.hoverPill(zoneNewTab, inset(slot, sc(3), sc(8)))
	p.icon(slot, "\uE710", palette.icon, false)
}

func (p *painter) drawTabs() {
	for i, slot := range app.tabRects() {
		tab := app.tabs.tabs[i]
		vr := tabVisualRect(slot)
		active := i == app.tabs.active
		hovered := app.hoverTab == i && (app.hovered == zoneTab || app.hovered == zoneTabClose)

		bg, txt, font := palette.tabInactive, palette.tabTextInactive, p.fText
		if active {
			bg, txt, font = palette.tabActive, palette.tabText, p.fTextBold
		} else if hovered {
			bg = palette.tabHover
		}
		if tab == app.menuTab {
			p.round(vr, palette.radius, rgb(0x1D, 0x9B, 0xF0))
			p.round(inset(vr, sc(2), sc(2)), palette.radius, bg)
		} else if bg != palette.bar {
			p.round(vr, palette.radius, bg)
		}

		width := slot.Right - slot.Left
		hasClose := app.tabHasClose(i, slot)
		title := tab.title
		if title == "" {
			title = "X"
		}
		cr := tabCloseRect(slot)
		textLeft := vr.Left + sc(14)
		if width < sc(84) {
			textLeft = vr.Left + sc(8)
		}
		if dot, ok := profileColor(tab.profile); ok {
			d := sc(8)
			dotTop := vr.Top + (vr.Bottom-vr.Top-d)/2
			dotLeft := textLeft - sc(4)
			if width < sc(60) {
				dotLeft = vr.Left + sc(3)
				dotTop = vr.Bottom - d - sc(2)
			} else {
				textLeft = dotLeft + d + sc(8)
			}
			p.round(win.RECT{Left: dotLeft, Top: dotTop, Right: dotLeft + d, Bottom: dotTop + d}, d/2, dot)
		}
		textRight := vr.Right - sc(6)
		if hasClose {
			textRight = cr.Left - 4
		}
		if tab.badge > 0 && width >= sc(120) {
			bw := badgeWidth(tab.badge)
			bh := sc(18)
			bt := vr.Top + (vr.Bottom-vr.Top-bh)/2
			p.badge(win.RECT{Left: textRight - bw, Top: bt, Right: textRight, Bottom: bt + bh}, tab.badge)
			textRight -= bw + 4
		} else if tab.badge > 0 {
			d := sc(8)
			p.round(win.RECT{Left: vr.Right - d - sc(2), Top: vr.Top + sc(2), Right: vr.Right - sc(2), Bottom: vr.Top + sc(2) + d}, d/2, rgb(0xF4, 0x21, 0x2E))
		}
		tr := win.RECT{Left: textLeft, Top: vr.Top, Right: textRight, Bottom: vr.Bottom}
		if tr.Right-tr.Left >= sc(12) {
			p.text(tr, title, txt, font, win.DT_LEFT|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)
		}
		if active {
			p.round(win.RECT{Left: vr.Left + sc(10), Top: vr.Bottom - sc(3), Right: vr.Right - sc(10), Bottom: vr.Bottom}, sc(1), rgb(0x1D, 0x9B, 0xF0))
		}
		if !hasClose {
			continue
		}

		if app.hovered == zoneTabClose && app.hoverTab == i {
			p.round(cr, (cr.Bottom-cr.Top)/2, palette.buttonHover)
		}
		closeCol := palette.tabTextInactive
		if active || hovered {
			closeCol = palette.tabText
		}
		p.icon(cr, "\uE711", closeCol, true)
	}
}

func (p *painter) drawZoom() {
	out, lab, in := app.zoomRect(zoneZoomOut), app.zoomRect(zoneZoomLabel), app.zoomRect(zoneZoomIn)
	whole := win.RECT{Left: out.Left, Top: out.Top, Right: in.Right, Bottom: out.Bottom}
	p.round(whole, (whole.Bottom-whole.Top)/2, palette.tabHover)
	p.hoverPill(zoneZoomOut, inset(out, 2, 2))
	p.hoverPill(zoneZoomLabel, inset(lab, 0, 2))
	p.hoverPill(zoneZoomIn, inset(in, 2, 2))
	p.icon(out, "\uE71F", palette.icon, true)
	p.icon(in, "\uE8A3", palette.icon, true)
	label := fmt.Sprintf("%d%%", int(cfg.Zoom*100+0.5))
	p.text(lab, label, palette.tabText, p.fZoom, win.DT_CENTER)
}

func (p *painter) drawSettings() {
	slot := app.settingsRect()
	pill := inset(slot, sc(3), sc(8))
	if t := app.tabs.Active(); t.kind == kindSettings {
		p.round(pill, palette.radius, palette.tabActive)
	} else {
		p.hoverPill(zoneSettings, pill)
	}
	p.icon(slot, "\uE713", palette.icon, false)
}

func (p *painter) drawWindowButtons() {
	draw := func(zone hitZone, glyph string) {
		r := app.winButtonRect(zone)
		col := palette.icon
		if app.hovered == zone {
			if zone == zoneClose {
				p.fill(r, palette.closeHover)
				col = palette.closeHoverIcon
			} else {
				p.fill(r, palette.buttonHover)
			}
		}
		p.icon(r, glyph, col, true)
	}
	draw(zoneMinimize, "\uE921")
	max := "\uE922"
	if isMaximized(app.hwnd) {
		max = "\uE923"
	}
	draw(zoneMaximize, max)
	draw(zoneClose, "\uE8BB")
}
