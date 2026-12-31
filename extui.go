//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/lxn/win"
)

const (
	extPopupClass = "XBrowserExtensionWindow"
	maxExtIcons   = 5
	extPopupW     = 380
	extPopupH     = 520

	idExtPopup   = 1
	idExtOptions = 2
	idExtManage  = 3
	idExtHide    = 4

	maxExtWebs     = 3
	extSizeTimer   = 1
	slotAddScript  = 27
	slotExecScript = 29
)

type extButton struct {
	id, name, popup, options, path string
	hidden                         bool
	icon                           win.HICON
}

type extRequest struct {
	id      string
	options bool
	url     string
	profile string
}

type extWindow struct {
	tab           *Tab
	id            string
	options       bool
	web           bool
	width, height int32
	polls         int
}

var (
	extButtons      []extButton
	extShown        []extButton
	extQueue        []extRequest
	extOpen         *extWindow
	extWebs         []*extWindow
	extClosedID     string
	extClosedAt     time.Time
	extClassCreated bool
	extConfirming   bool
	extTrusted      = map[string]bool{}

	pLoadBitmap   = gdiplusDLL.NewProc("GdipCreateBitmapFromFile")
	pBitmapToIcon = gdiplusDLL.NewProc("GdipCreateHICONFromBitmap")
	pDisposeImage = gdiplusDLL.NewProc("GdipDisposeImage")
)

type extUIManifest struct {
	Action        extAction `json:"action"`
	BrowserAction extAction `json:"browser_action"`
	OptionsPage   string    `json:"options_page"`
	OptionsUI     struct {
		Page string `json:"page"`
	} `json:"options_ui"`
	Icons map[string]string `json:"icons"`
}

type extAction struct {
	Popup string          `json:"default_popup"`
	Icon  json.RawMessage `json:"default_icon"`
}

func extPagePath(s string) string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "/")
	file := s
	if i := strings.IndexAny(file, "?#"); i >= 0 {
		file = file[:i]
	}
	if file == "" || strings.ContainsAny(s, "\\:") || !filepath.IsLocal(filepath.FromSlash(file)) {
		return ""
	}
	return s
}

func pickIcon(icons map[string]string) string {
	sizes := make([]int, 0, len(icons))
	bySize := map[int]string{}
	for k, v := range icons {
		if n, err := strconv.Atoi(k); err == nil {
			sizes = append(sizes, n)
			bySize[n] = v
		}
	}
	if len(sizes) == 0 {
		return ""
	}
	sort.Ints(sizes)
	for _, n := range sizes {
		if n >= 32 {
			return bySize[n]
		}
	}
	return bySize[sizes[len(sizes)-1]]
}

func readExtUI(dir string) (popup, options, icon string) {
	b, err := readLimited(filepath.Join(dir, "manifest.json"), maxConfigBytes)
	if err != nil {
		return
	}
	var m extUIManifest
	if json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &m) != nil {
		return
	}
	action := m.Action
	if action.Popup == "" && action.Icon == nil {
		action = m.BrowserAction
	}
	popup = extPagePath(action.Popup)
	options = extPagePath(m.OptionsUI.Page)
	if options == "" {
		options = extPagePath(m.OptionsPage)
	}
	var one string
	var many map[string]string
	if json.Unmarshal(action.Icon, &one) != nil && json.Unmarshal(action.Icon, &many) == nil {
		one = pickIcon(many)
	}
	if one == "" {
		one = pickIcon(m.Icons)
	}
	if one = extPagePath(one); one != "" {
		icon = filepath.Join(dir, filepath.FromSlash(one))
	}
	return
}

func loadExtIcon(path string) win.HICON {
	if path == "" || !gdiplusReady {
		return 0
	}
	if st, err := os.Stat(path); err != nil || st.Size() > 1<<20 {
		return 0
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0
	}
	var bmp uintptr
	if s, _, _ := pLoadBitmap.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&bmp))); s != 0 || bmp == 0 {
		return 0
	}
	defer pDisposeImage.Call(bmp)
	var icon uintptr
	if s, _, _ := pBitmapToIcon.Call(bmp, uintptr(unsafe.Pointer(&icon))); s != 0 {
		return 0
	}
	return win.HICON(icon)
}

func refreshExtensionUI() {
	for _, b := range extButtons {
		if b.icon != 0 {
			win.DestroyIcon(b.icon)
		}
	}
	extButtons = nil
	if extensionsActive {
		for _, e := range cfg.Extensions {
			if e.Removed || !e.Enabled || e.failed || e.ID == "" || !storeIDPattern.MatchString(e.ID) {
				continue
			}
			if _, hash, ok := readExtManifest(e.Path); !ok || hash != e.Hash {
				continue
			}
			popup, options, icon := readExtUI(e.Path)
			extButtons = append(extButtons, extButton{id: e.ID, name: e.Name, path: e.Path, hidden: e.Hidden, popup: popup, options: options, icon: loadExtIcon(icon)})
		}
	}
	extShown = nil
	for _, b := range extButtons {
		if !b.hidden {
			extShown = append(extShown, b)
		}
	}
	if app != nil && app.tabs != nil {
		app.layout()
	}
}

func findExtButton(id string) *extButton {
	for i := range extButtons {
		if extButtons[i].id == id {
			return &extButtons[i]
		}
	}
	return nil
}

func (c *ChromeWindow) extSlots() int {
	if len(extButtons) == 0 {
		return 0
	}
	room := c.zoomRect(zoneZoomOut).Left - sc(8) - (6 + navBtnW*3 + sc(4)) - sc(200)
	n := int(room/sc(34)) - 1
	if n > len(extShown) {
		n = len(extShown)
	}
	if n > maxExtIcons {
		n = maxExtIcons
	}
	if n < 0 {
		n = 0
	}
	return n + 1
}

func (c *ChromeWindow) extAreaLeft() int32 {
	return c.zoomRect(zoneZoomOut).Left - int32(c.extSlots())*sc(34)
}

func (c *ChromeWindow) extRect(i int) win.RECT {
	left := c.extAreaLeft() + int32(i)*sc(34)
	return win.RECT{Left: left, Top: toolbarTop + sc(5), Right: left + sc(34), Bottom: toolbarTop + toolbarH - sc(5)}
}

func (p *painter) drawExtensions() {
	n := app.extSlots()
	for i := 0; i < n; i++ {
		r := app.extRect(i)
		if app.hovered == zoneExt && app.hoverTab == i {
			p.round(r, palette.radius, palette.buttonHover)
		}
		if i == n-1 {
			p.icon(r, "\uEA86", palette.icon, false)
			continue
		}
		b := extShown[i]
		if b.icon == 0 {
			letter := []rune(b.name + "?")
			p.text(r, strings.ToUpper(string(letter[:1])), palette.icon, p.fTextBold, win.DT_CENTER)
			continue
		}
		size := sc(18)
		x := r.Left + (r.Right-r.Left-size)/2
		y := r.Top + (r.Bottom-r.Top-size)/2
		win.DrawIconEx(p.hdc, x, y, b.icon, size, size, 0, 0, win.DI_NORMAL)
	}
}

func queueExtRequest(r extRequest) {
	if r.url == "" {
		for i, q := range extQueue {
			if q.url == "" {
				extQueue = append(extQueue[:i], extQueue[i+1:]...)
				break
			}
		}
	}
	if len(extQueue) >= 4 {
		return
	}
	extQueue = append(extQueue, r)
	win.PostMessage(app.hwnd, wmAppAction, actExtOpen, 0)
}

func requestExtPage(id string, options bool) {
	queueExtRequest(extRequest{id: id, options: options})
}

func clickExtension(i int) {
	if i == app.extSlots()-1 {
		showExtensionList()
		return
	}
	if i < 0 || i >= len(extShown) {
		return
	}
	b := extShown[i]
	switch {
	case b.popup != "":
		if b.id == extClosedID && time.Since(extClosedAt) < 300*time.Millisecond {
			return
		}
		requestExtPage(b.id, false)
	case b.options != "":
		requestExtPage(b.id, true)
	default:
		showExtensionMenu(i)
	}
}

func trackExtMenu(anchor int, build func(menu win.HMENU)) uintptr {
	menu := win.CreatePopupMenu()
	brush := createSolidBrush(currentMenuColors().bg)
	menuItems = nil
	defer func() {
		win.DestroyMenu(menu)
		win.DeleteObject(win.HGDIOBJ(brush))
		menuItems = nil
	}()
	build(menu)
	setMenuBackground(menu, brush)
	r := app.extRect(anchor)
	pt := win.POINT{X: r.Right, Y: r.Bottom + sc(4)}
	win.ClientToScreen(app.hwnd, &pt)
	setTooltip("")
	app.hovered, app.hoverTab = zoneExt, anchor
	repaintBar()
	win.SetForegroundWindow(app.hwnd)
	cmd := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON|win.TPM_RIGHTALIGN, pt.X, pt.Y, 0, app.hwnd, nil)
	win.PostMessage(app.hwnd, win.WM_NULL, 0, 0)
	app.hovered, app.hoverTab = zoneNone, -1
	invalidateBar()
	return uintptr(cmd)
}

func extMenuItem(b extButton, text string) *menuItem {
	return &menuItem{text: truncateMenuText(text), icon: "\uEA86", hicon: b.icon}
}

func showExtensionMenu(i int) {
	if i < 0 || i >= len(extShown) || i == app.extSlots()-1 {
		showExtensionList()
		return
	}
	b := extShown[i]
	cmd := trackExtMenu(i, func(menu win.HMENU) {
		appendHeader(menu, b.name)
		if b.popup != "" {
			appendItem(menu, win.MF_STRING, idExtPopup, extMenuItem(b, T("menu_ext_open")))
		}
		if b.options != "" {
			appendItem(menu, win.MF_STRING, idExtOptions, &menuItem{text: T("menu_ext_settings"), icon: "\uE713"})
		}
		appendItem(menu, win.MF_STRING, idExtHide, &menuItem{text: T("menu_ext_hide"), icon: "\uE77A"})
		appendSeparator(menu)
		appendItem(menu, win.MF_STRING, idExtManage, &menuItem{text: T("menu_ext_manage"), icon: "\uE90F"})
	})
	switch cmd {
	case idExtPopup:
		requestExtPage(b.id, false)
	case idExtOptions:
		requestExtPage(b.id, true)
	case idExtHide:
		setExtensionHidden(b.path, true)
		app.tabs.pushStateAll()
	case idExtManage:
		app.tabs.OpenSettings()
		app.layout()
	}
}

func showExtensionList() {
	list := append([]extButton{}, extButtons...)
	cmd := trackExtMenu(app.extSlots()-1, func(menu win.HMENU) {
		appendHeader(menu, T("tip_extensions"))
		for i, b := range list {
			if b.popup != "" {
				appendItem(menu, win.MF_STRING, uintptr(100+i*2), extMenuItem(b, b.name))
			}
			if b.options != "" {
				appendItem(menu, win.MF_STRING, uintptr(101+i*2), &menuItem{text: truncateMenuText(T("menu_ext_options", b.name)), icon: "\uE713"})
			}
		}
		if len(list) > 0 {
			appendSeparator(menu)
			appendHeader(menu, T("menu_ext_toolbar"))
		}
		for i, b := range list {
			it := extMenuItem(b, b.name)
			it.toggle, it.checked = true, !b.hidden
			appendItem(menu, win.MF_STRING, uintptr(200+i), it)
		}
		appendSeparator(menu)
		appendItem(menu, win.MF_STRING, idExtManage, &menuItem{text: T("menu_ext_manage"), icon: "\uE90F"})
	})
	if cmd >= 200 && int(cmd-200) < len(list) {
		b := list[cmd-200]
		setExtensionHidden(b.path, !b.hidden)
		app.tabs.pushStateAll()
	} else if cmd == idExtManage {
		app.tabs.OpenSettings()
		app.layout()
	} else if cmd >= 100 && int(cmd-100)/2 < len(list) {
		requestExtPage(list[(cmd-100)/2].id, cmd%2 == 1)
	}
}

func requestExtWeb(id, url, profile string) {
	queueExtRequest(extRequest{id: id, url: url, profile: profile})
}

func openQueuedExtPages() {
	if len(extQueue) == 0 || app.tabs.embedding || extConfirming {
		return
	}
	r := extQueue[0]
	extQueue = extQueue[1:]
	if r.url != "" {
		if confirmExtLink(r) {
			openExtWeb(r)
		}
	} else {
		openExtWindow(r)
	}
	if len(extQueue) > 0 {
		win.PostMessage(app.hwnd, wmAppAction, actExtOpen, 0)
	}
}

func confirmExtLink(r extRequest) bool {
	u, err := url.Parse(r.url)
	if err != nil {
		return false
	}
	if u.Scheme != "https" {
		return true
	}
	key := r.id + "\n" + strings.ToLower(u.Host)
	if extTrusted[key] {
		return true
	}
	name := r.id
	if b := findExtButton(r.id); b != nil {
		name = b.name
	}
	text, err := syscall.UTF16PtrFromString(strings.ReplaceAll(T("ext_open_confirm", name, truncateRunes(u.Host, 200)), "\x00", ""))
	if err != nil {
		return false
	}
	title, _ := syscall.UTF16PtrFromString("XBrowser")
	extConfirming = true
	answer := win.MessageBox(app.hwnd, text, title, win.MB_YESNOCANCEL|win.MB_ICONWARNING|win.MB_DEFBUTTON2)
	extConfirming = false
	if len(extQueue) > 0 {
		win.PostMessage(app.hwnd, wmAppAction, actExtOpen, 0)
	}
	switch answer {
	case win.IDYES:
		extTrusted[key] = true
		return true
	case win.IDNO:
		openExternal(r.url)
	}
	return false
}

func registerExtWindowClass(h win.HINSTANCE) {
	if extClassCreated {
		return
	}
	wc := win.WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
		LpfnWndProc:   syscall.NewCallback(extWndProc),
		HInstance:     h,
		HCursor:       win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
		HbrBackground: win.HBRUSH(win.GetStockObject(win.WHITE_BRUSH)),
		LpszClassName: syscall.StringToUTF16Ptr(extPopupClass),
	}
	extClassCreated = win.RegisterClassEx(&wc) != 0
}

func findExtView(hwnd win.HWND) *extWindow {
	if extOpen != nil && extOpen.tab.hwnd == hwnd {
		return extOpen
	}
	for _, w := range extWebs {
		if w.tab.hwnd == hwnd {
			return w
		}
	}
	return nil
}

func extWndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	w := findExtView(hwnd)
	if w == nil {
		if msg == win.WM_CLOSE {
			return 0
		}
		return win.DefWindowProc(hwnd, msg, wParam, lParam)
	}
	switch msg {
	case win.WM_CLOSE:
		w.close()
		return 0
	case win.WM_ACTIVATE:
		if !w.web && !w.options && win.LOWORD(uint32(wParam)) == win.WA_INACTIVE && w.tab.ready {
			win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
		}
	case win.WM_TIMER:
		if wParam == extSizeTimer {
			w.measure()
			return 0
		}
	case win.WM_SIZE:
		if w.tab.ready {
			w.tab.chromium.Resize()
		}
	case win.WM_MOVE:
		if w.tab.ready {
			_ = w.tab.chromium.NotifyParentWindowPositionChanged()
		}
	case win.WM_SETFOCUS:
		if w.tab.ready {
			w.tab.chromium.Focus()
		}
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}

func (w *extWindow) close() {
	if w == extOpen {
		closeExtWindow()
		return
	}
	for i, x := range extWebs {
		if x == w {
			extWebs = append(extWebs[:i], extWebs[i+1:]...)
			w.tab.destroy()
			return
		}
	}
}

func closeExtWindow() {
	w := extOpen
	if w == nil {
		return
	}
	extOpen = nil
	extClosedID, extClosedAt = w.id, time.Now()
	debugLog("拡張機能の画面を閉じます")
	win.KillTimer(w.tab.hwnd, extSizeTimer)
	w.tab.destroy()
}

func extWorkArea() win.RECT {
	mi := win.MONITORINFO{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	win.GetMonitorInfo(win.MonitorFromWindow(app.hwnd, win.MONITOR_DEFAULTTONEAREST), &mi)
	return mi.RcWork
}

func placeExtWindow(hwnd win.HWND, options bool, w, h int32) {
	area := extWorkArea()
	if w > area.Right-area.Left {
		w = area.Right - area.Left
	}
	if h > area.Bottom-area.Top {
		h = area.Bottom - area.Top
	}
	var x, y int32
	if options {
		x = area.Left + (area.Right-area.Left-w)/2
		y = area.Top + (area.Bottom-area.Top-h)/2
	} else {
		pt := win.POINT{X: app.zoomRect(zoneZoomOut).Left, Y: chromeH}
		win.ClientToScreen(app.hwnd, &pt)
		x, y = pt.X-w, pt.Y
		if x < area.Left {
			x = area.Left
		}
		if y+h > area.Bottom {
			y = area.Bottom - h
		}
	}
	win.SetWindowPos(hwnd, 0, x, y, w, h, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
}

const extPopupScript = `(function (target) {
  if (location.protocol !== 'chrome-extension:' || window !== window.top) return;
  window.__xbShim = 1;
  window.close = function () { window.__xbClose = 1; };
  if (!target) return;
  function patch(api) {
    var tabs = api && api.tabs;
    if (!tabs || !tabs.query || tabs.__xb) return;
    var orig = tabs.query.bind(tabs);
    var all = function (q) { return new Promise(function (res) { orig(q, res); }); };
    var origin = new URL(target).origin;
    var pick = function (list) {
      var c = (list || []).filter(function (t) { return !t.url || /^https?:/.test(t.url); });
      var hit = c.filter(function (t) { return t.url === target; });
      if (!hit.length) hit = c.filter(function (t) { return t.url && t.url.indexOf(origin + '/') === 0; });
      if (!hit.length) hit = c;
      return hit.slice(0, 1).map(function (t) {
        return Object.assign({}, t, { url: t.url || target, active: true });
      });
    };
    tabs.query = function (q, cb) {
      if (!q || !q.active || !(q.currentWindow || q.lastFocusedWindow)) return orig.apply(null, arguments);
      var p = all({}).then(function (list) {
        var r = pick(list);
        return r.length ? r : all(q);
      });
      if (cb) { p.then(cb); return; }
      return p;
    };
    tabs.__xb = 1;
  }
  patch(window.chrome);
  patch(window.browser);
})(%s);`

const extMeasureScript = `(function () {
  var d = document.documentElement, b = document.body;
  if (!b) return null;
  var s = d.style, w0 = s.width, h0 = s.height;
  s.width = 'max-content';
  s.height = 'max-content';
  var r = d.getBoundingClientRect();
  var w = Math.max(r.width, b.offsetWidth, b.scrollWidth);
  var h = Math.max(r.height, b.offsetHeight, b.scrollHeight);
  s.width = w0;
  s.height = h0;
  return [Math.ceil(w), Math.ceil(h), window.devicePixelRatio || 1, window.__xbClose || 0, window.__xbShim || 0];
})()`

func (w *extWindow) webview() uintptr {
	return uintptr(unsafe.Pointer(w.tab.chromium.GetWebView()))
}

func (w *extWindow) measure() {
	if extOpen != w || !w.tab.ready || w.tab.closed {
		return
	}
	wv := w.webview()
	if wv == 0 {
		return
	}
	js, err := syscall.UTF16PtrFromString(extMeasureScript)
	if err != nil {
		return
	}
	startComCall(wv, slotExecScript, func(errCode, result uintptr) {
		var v []float64
		if int32(errCode) < 0 || extOpen != w || json.Unmarshal([]byte(comReadBorrowedString(result)), &v) != nil || len(v) != 5 {
			return
		}
		if v[3] != 0 {
			win.PostMessage(w.tab.hwnd, win.WM_CLOSE, 0, 0)
			return
		}
		if v[0] < 1 || v[1] < 1 || v[2] <= 0 || v[2] > 8 {
			return
		}
		width := int32(math.Min(math.Max(v[0], 200), 800)*v[2]) + 2
		height := int32(math.Min(math.Max(v[1], 100), 600)*v[2]) + 2
		if w.polls++; w.polls == 12 {
			win.SetTimer(w.tab.hwnd, extSizeTimer, 1000, 0)
		}
		if width != w.width || height != w.height {
			if w.width == 0 {
				debugLog("拡張機能の画面サイズ w=%d h=%d shim=%.0f", width, height, v[4])
			}
			w.width, w.height = width, height
			placeExtWindow(w.tab.hwnd, false, width, height)
		}
	}, uintptr(unsafe.Pointer(js)))
}

func (w *extWindow) onLink(uri string) {
	switch {
	case strings.HasPrefix(uri, "chrome-extension://"+w.id+"/"):
		requestExtWeb(w.id, uri, w.tab.profile)
	case isXURL(uri):
		queueOpenTab(uri, w.tab.profile)
	case strings.HasPrefix(uri, "https://") && isHTTPURL(uri):
		requestExtWeb(w.id, uri, w.tab.profile)
	case isHTTPURL(uri):
		openExternal(uri)
	}
}

func (w *extWindow) allowed(uri string) bool {
	if uri == "about:blank" || strings.HasPrefix(uri, "chrome-extension://"+w.id+"/") {
		return true
	}
	return w.web && strings.HasPrefix(uri, "https://")
}

func (w *extWindow) setTitle(uri string) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "https" {
		return
	}
	setWindowText(w.tab.hwnd, "https://"+u.Host)
}

func (w *extWindow) installHooks() {
	wv := uintptr(unsafe.Pointer(w.tab.chromium.GetICoreWebView2_3()))
	if wv == 0 {
		return
	}
	w.tab.wv = wv
	add := func(addSlot, removeSlot int, fn func(sender, args uintptr) uintptr) {
		if h, ok := comAddHook(wv, addSlot, removeSlot, fn); ok {
			w.tab.hooks = append(w.tab.hooks, h)
		}
	}
	add(slotAddNavigationStarting, slotRemoveNavigationStarting, func(_, args uintptr) uintptr {
		uri := comArgsURI(args, slotNavArgsURI)
		if w.allowed(uri) {
			if w.web {
				w.setTitle(uri)
			}
			return 0
		}
		comCall(args, slotNavArgsCancel, 1)
		w.onLink(uri)
		return 0
	})
	add(slotAddNewWindowRequested, slotRemoveNewWindowRequested, func(_, args uintptr) uintptr {
		comCall(args, slotNewWinHandled, 1)
		uri := comArgsURI(args, slotNewWinArgsURI)
		if w.web && w.allowed(uri) {
			w.tab.chromium.Navigate(uri)
			return 0
		}
		w.onLink(uri)
		return 0
	})
}

func embedExtView(chromium *edge.Chromium, hwnd win.HWND) bool {
	app.tabs.embedding = true
	defer func() {
		app.tabs.embedding = false
		if len(reapQueue) > 0 || len(retiredCom) > 0 {
			win.PostMessage(app.hwnd, wmAppAction, actReap, 0)
		}
		if len(pendingTabs) > 0 {
			win.PostMessage(app.hwnd, wmAppAction, actOpenTabs, 0)
		}
		if len(extQueue) > 0 {
			win.PostMessage(app.hwnd, wmAppAction, actExtOpen, 0)
		}
	}()
	return chromium.Embed(uintptr(hwnd))
}

func createExtView(w *extWindow, profile, title string, style, exStyle uint32, width, height int32) bool {
	if app.tabs.embedding {
		return false
	}
	dataDir := profileDataDir(profile)
	hInstance := win.GetModuleHandle(nil)
	registerExtWindowClass(hInstance)
	name, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	hwnd := win.CreateWindowEx(exStyle, syscall.StringToUTF16Ptr(extPopupClass), name,
		style, 0, 0, width, height, app.hwnd, 0, hInstance, nil)
	if hwnd == 0 {
		return false
	}
	placeExtWindow(hwnd, w.web || w.options, width, height)
	win.ShowWindow(hwnd, win.SW_SHOW)

	chromium := edge.NewChromium()
	chromium.DataPath = dataDir
	chromium.EnableExtensions = true
	chromium.SharedEnv = envCache[dataDir]

	if !embedExtView(chromium, hwnd) {
		debugLog("拡張機能の画面を作成できません")
		win.DestroyWindow(hwnd)
		return false
	}
	cacheEnv(dataDir, chromium)

	w.tab = &Tab{hwnd: hwnd, chromium: chromium, profile: profile, ready: true, kind: kindSettings}
	if settings, err := chromium.GetSettings(); err == nil {
		_ = settings.PutAreDevToolsEnabled(false)
	}
	chromium.AcceleratorKeyCallback = func(vk uint) bool {
		if vk == win.VK_ESCAPE && !w.web && !w.options {
			win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
			return true
		}
		return false
	}
	chromium.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, args *edge.ICoreWebView2NavigationCompletedEventArgs) {
		defer guardPanic("extension")
		if args != nil && !args.IsSuccess() {
			debugLog("拡張機能の画面を読み込めません status=%d", args.WebErrorStatus())
		}
	}
	w.installHooks()
	win.SetForegroundWindow(hwnd)
	_ = chromium.Show()
	chromium.Resize()
	_ = chromium.NotifyParentWindowPositionChanged()
	chromium.Focus()
	return true
}

func openExtWeb(r extRequest) {
	if len(extWebs) >= maxExtWebs {
		extWebs[0].close()
	}
	w := &extWindow{id: r.id, web: true}
	if !createExtView(w, r.profile, "XBrowser", win.WS_OVERLAPPEDWINDOW|win.WS_CLIPCHILDREN, 0, sc(1000), sc(750)) {
		return
	}
	extWebs = append(extWebs, w)
	w.setTitle(r.url)
	w.tab.chromium.Navigate(r.url)
}

func openExtWindow(r extRequest) {
	b := findExtButton(r.id)
	if b == nil {
		return
	}
	page, name := b.popup, b.name
	if r.options {
		page = b.options
	}
	if page == "" {
		return
	}
	closeExtWindow()
	active := app.tabs.Active()
	profile, target := active.profile, ""
	if active.kind == kindWeb && isHTTPURL(active.url) {
		target = active.url
	}

	style, exStyle := uint32(win.WS_POPUP|win.WS_BORDER|win.WS_CLIPCHILDREN), uint32(win.WS_EX_TOOLWINDOW)
	width, height := sc(extPopupW), sc(extPopupH)
	if r.options {
		style, exStyle = win.WS_OVERLAPPEDWINDOW|win.WS_CLIPCHILDREN, 0
		width, height = sc(900), sc(700)
	}
	w := &extWindow{id: r.id, options: r.options}
	if !createExtView(w, profile, name, style, exStyle, width, height) {
		return
	}
	extOpen = w
	debugLog("拡張機能の画面を作成しました")

	uri := "chrome-extension://" + r.id + "/" + page
	debugLog("拡張機能の画面 id=%s page=%s", r.id, page)
	if r.options {
		w.tab.chromium.Navigate(uri)
		return
	}
	quoted, _ := json.Marshal(target)
	js, err := syscall.UTF16PtrFromString(fmt.Sprintf(extPopupScript, quoted))
	if err != nil {
		w.tab.chromium.Navigate(uri)
		return
	}
	wv := w.webview()
	if wv == 0 {
		w.tab.chromium.Navigate(uri)
		return
	}
	startComCall(wv, slotAddScript, func(_, _ uintptr) {
		if extOpen != w || !w.tab.ready || w.tab.closed {
			return
		}
		debugLog("拡張機能の画面を読み込みます")
		w.tab.chromium.Navigate(uri)
		win.SetTimer(w.tab.hwnd, extSizeTimer, 300, 0)
	}, uintptr(unsafe.Pointer(js)))
}
