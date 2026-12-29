//go:build windows

package main

import (
	"encoding/json"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/lxn/win"
)

const tabContainerClass = "XBrowserTabContainer"

func registerTabContainerClass(hInstance win.HINSTANCE) {
	wc := win.WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
		LpfnWndProc:   syscall.NewCallback(win.DefWindowProc),
		HInstance:     hInstance,
		HCursor:       win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
		LpszClassName: syscall.StringToUTF16Ptr(tabContainerClass),
	}
	win.RegisterClassEx(&wc)
}

type Tab struct {
	hwnd       win.HWND
	chromium   *edge.Chromium
	title      string
	url        string
	profile    string
	ready      bool
	themeTried string
	badge      int
	kind       string
	selection  string

	lastTranslate time.Time
	lastOpenTab   time.Time

	closed         bool
	suspended      bool
	suspendPending bool
	pendingURL     string
	lastRetry      time.Time
	hiddenAt       time.Time
	wv             uintptr
	hooks          []comHook
}

func (t *Tab) Eval(js string) {
	if t.chromium != nil {
		t.chromium.Eval(js)
	}
}

type TabManager struct {
	parent      win.HWND
	tabs        []*Tab
	active      int
	lastContent win.RECT
	windowTitle string
	embedding   bool
}

func newTabManager(parent win.HWND) *TabManager {
	initDebugLog(appBaseDir())
	debugLog("TabManager作成 baseDir=%s", appBaseDir())
	return &TabManager{parent: parent, active: -1}
}

func (m *TabManager) Active() *Tab {
	if m.active < 0 || m.active >= len(m.tabs) {
		return &Tab{}
	}
	return m.tabs[m.active]
}

func (m *TabManager) AddTab(url string, profile string) {
	m.addTab(url, profile, true)
}

var envCache = map[string]*edge.ICoreWebView2Environment{}

func cacheEnv(dir string, c *edge.Chromium) {
	if envCache[dir] != nil {
		return
	}
	if env := c.Environment(); env != nil {
		p := uintptr(unsafe.Pointer(env))
		comCall(p, 1)
		envCache[dir] = env
	}
}

func dropEnvCache(dir string) {
	if env := envCache[dir]; env != nil {
		comCall(uintptr(unsafe.Pointer(env)), 2)
		delete(envCache, dir)
	}
}

func (m *TabManager) addTab(url string, profile string, activate bool) {
	if m.embedding {
		if activate {
			deferOpenTab(url, profile)
		}
		return
	}
	m.embedding = true
	defer func() {
		m.embedding = false
		if len(reapQueue) > 0 || len(retiredCom) > 0 {
			win.PostMessage(app.hwnd, wmAppAction, actReap, 0)
		}
		if len(pendingTabs) > 0 && appReady {
			win.PostMessage(app.hwnd, wmAppAction, actOpenTabs, 0)
		}
		if len(extQueue) > 0 {
			win.PostMessage(app.hwnd, wmAppAction, actExtOpen, 0)
		}
	}()
	hInstance := win.GetModuleHandle(nil)
	child := win.CreateWindowEx(
		0,
		syscall.StringToUTF16Ptr(tabContainerClass),
		syscall.StringToUTF16Ptr(""),
		win.WS_CHILD|win.WS_VISIBLE|win.WS_CLIPCHILDREN|win.WS_CLIPSIBLINGS,
		0, 0, 10, 10,
		m.parent, 0, hInstance, nil,
	)

	tab := &Tab{hwnd: child, url: url, title: T("title_new"), profile: profile, kind: kindOfURL(url)}
	chromium := edge.NewChromium()
	chromium.DataPath = profileDataDir(profile)
	chromium.EnableExtensions = extensionsActive
	debugLog("プロファイル=%s dataDir=%s", profileLabel(profile), chromium.DataPath)
	chromium.MessageCallback = func(msg string) {
		defer guardPanic("message")
		handleTabMessage(tab, msg)
	}
	chromium.NavigationCompletedCallback = func(sender *edge.ICoreWebView2, args *edge.ICoreWebView2NavigationCompletedEventArgs) {
		defer guardPanic("navigation")
		debugLog("NavigationCompleted")
		if args != nil {
			if args.IsSuccess() {
				tab.pendingURL = ""
			} else {
				tab.onNavigationFailed(args.WebErrorStatus())
			}
		}
		applyZoomTo(chromium)
	}
	tab.chromium = chromium
	chromium.AcceleratorKeyCallback = func(vk uint) bool {
		defer guardPanic("accelerator")
		if win.GetKeyState(win.VK_CONTROL) >= 0 {
			return false
		}
		switch vk {
		case 0xBB, 0x6B:
			m.ZoomStep(1)
			return true
		case 0xBD, 0x6D:
			m.ZoomStep(-1)
			return true
		case 0x30, 0x60:
			m.ZoomReset()
			return true
		case 0x4C:
			win.PostMessage(app.hwnd, wmAppAction, actFocusAddress, 0)
			return true
		case 0x4E:
			win.PostMessage(app.hwnd, wmAppAction, actNewTab, 0)
			return true
		case 0x44:
			if win.GetKeyState(win.VK_SHIFT) < 0 {
				win.PostMessage(app.hwnd, wmAppAction, actToggleTheme, 0)
				return true
			}
		case 0xBC:
			win.PostMessage(app.hwnd, wmAppAction, actOpenSettings, 0)
			return true
		}
		return false
	}

	debugLog("Embed開始 url=%s", url)
	dataDir := chromium.DataPath
	if env := envCache[dataDir]; env != nil {
		chromium.SharedEnv = env
	}
	embedded := chromium.Embed(uintptr(child))
	if !embedded && chromium.SharedEnv != nil && !chromium.Quit && !chromium.TimedOut {
		debugLog("共有Environmentでの作成に失敗したため作り直します")
		dropEnvCache(dataDir)
		chromium.ResetForRetry()
		embedded = chromium.Embed(uintptr(child))
	}
	if !embedded {
		m.embedding = false
		debugLog("Embed失敗 quit=%v", chromium.Quit)
		win.DestroyWindow(child)
		if chromium.Quit {
			return
		}
		win.MessageBox(m.parent,
			mustUTF16(T("err_webview2")),
			mustUTF16("xbrowser"), win.MB_ICONERROR)
		if len(m.tabs) == 0 {
			os.Exit(1)
		}
		return
	}
	debugLog("Embed成功")
	cacheEnv(dataDir, chromium)
	m.tabs = append(m.tabs, tab)
	newIndex := len(m.tabs) - 1
	tab.ready = true
	applyZoomTo(chromium)

	if settings, err := chromium.GetSettings(); err == nil {
		_ = settings.PutAreDefaultContextMenusEnabled(true)
		_ = settings.PutAreDevToolsEnabled(false)

		_ = settings.PutIsZoomControlEnabled(false)
	}

	if controller := chromium.GetController(); controller != nil {
		if c2 := controller.GetICoreWebView2Controller2(); c2 != nil {
			_ = c2.PutDefaultBackgroundColor(edge.COREWEBVIEW2_COLOR{A: 255, R: 255, G: 255, B: 255})
		}
	}

	applyNotificationSetting(chromium)
	tab.installHooks()
	syncExtensions(tab)

	chromium.Init(injectScript())
	for _, s := range pluginScripts() {
		chromium.Init(s)
	}
	if tab.kind != kindWeb {
		debugLog("ローカルページ表示 kind=%s", tab.kind)
		mapBackgroundHost(chromium)
		tab.loadLocal()
	} else {
		debugLog("Navigate呼び出し url=%s", url)
		chromium.Navigate(url)
	}

	if activate {
		m.switchTo(newIndex)
		return
	}
	win.ShowWindow(tab.hwnd, win.SW_HIDE)
	_ = chromium.Hide()
}

// WebView2は作成後にDataPathを変えられないため、閉じて同じ位置に開き直す
func (m *TabManager) SwitchTabProfile(idx int, profile string) {
	if idx < 0 || idx >= len(m.tabs) {
		return
	}
	if m.embedding {
		return
	}
	old := m.tabs[idx]
	url := old.url
	if url == "" || (!isLocalURL(url) && !isHTTPURL(url)) {
		url = homeURL
	}
	before := len(m.tabs)
	m.addTab(url, profile, false)
	if len(m.tabs) != before+1 {
		return
	}
	last := len(m.tabs) - 1
	t := m.tabs[last]
	at := m.indexOf(old)
	if at < 0 {
		m.Switch(last)
		return
	}
	m.tabs[last] = nil
	m.tabs = m.tabs[:last]
	m.tabs[at] = t
	old.destroy()
	m.active = at
	m.Switch(at)
}

func (m *TabManager) syncWindowTitle() {
	title := "X"
	if t := m.Active(); t != nil && t.kind == kindWeb && t.title != "" {
		title = t.title
	}
	if title != m.windowTitle {
		m.windowTitle = title
		setWindowText(m.parent, title)
		discordSetTitle(title)
	}
}

func (m *TabManager) Switch(i int) {
	if m.embedding {
		return
	}
	m.switchTo(i)
}

func (m *TabManager) switchTo(i int) {
	if i < 0 || i >= len(m.tabs) {
		return
	}
	for idx, t := range m.tabs {
		if idx != i {
			if t.hiddenAt.IsZero() {
				t.hiddenAt = time.Now()
			}
			win.ShowWindow(t.hwnd, win.SW_HIDE)
			if t.ready {
				_ = t.chromium.Hide()
			}
		}
	}
	m.active = i
	m.tabs[i].resume()
	win.ShowWindow(m.tabs[i].hwnd, win.SW_SHOW)
	m.Refresh()
	m.syncWindowTitle()
	if m.tabs[i].ready {
		m.tabs[i].chromium.Focus()
		m.tabs[i].pushState()
	}
	refreshAddress(false)
}

func (m *TabManager) Refresh() {
	if m.active < 0 || m.active >= len(m.tabs) {
		return
	}
	t := m.tabs[m.active]
	if !t.ready {
		return
	}
	m.resizeActive()
	{
		_ = t.chromium.Show()
		_ = t.chromium.NotifyParentWindowPositionChanged()
	}
}

func (m *TabManager) indexOf(t *Tab) int {
	for i, x := range m.tabs {
		if x == t {
			return i
		}
	}
	return -1
}

func (m *TabManager) removeAt(i int) {
	copy(m.tabs[i:], m.tabs[i+1:])
	m.tabs[len(m.tabs)-1] = nil
	m.tabs = m.tabs[:len(m.tabs)-1]
}

var reapQueue []*Tab

func (t *Tab) destroy() {
	if t.closed {
		return
	}
	t.closed = true
	t.removeHooks()
	if t.chromium != nil {
		t.chromium.MessageCallback = nil
		t.chromium.NavigationCompletedCallback = nil
		t.chromium.AcceleratorKeyCallback = nil
	}
	win.ShowWindow(t.hwnd, win.SW_HIDE)
	reapQueue = append(reapQueue, t)
	win.PostMessage(app.hwnd, wmAppAction, actReap, 0)
}

var retiredCom []uintptr

func retireCom(addr uintptr) {
	retiredCom = append(retiredCom, addr)
	win.PostMessage(app.hwnd, wmAppAction, actReap, 0)
}

func reapTabs() {
	if app != nil && app.tabs != nil && app.tabs.embedding {
		return
	}
	for _, addr := range retiredCom {
		if o := comObjects[addr]; o != nil {
			o.pin.Unpin()
			delete(comObjects, addr)
		}
	}
	retiredCom = nil
	queue := reapQueue
	reapQueue = nil
	for _, t := range queue {
		if t.ready && t.chromium != nil {
			t.ready = false
			releaseWebView(t)
		}
		win.DestroyWindow(t.hwnd)
	}
}

func (m *TabManager) Close(i int) {
	if m.embedding {
		return
	}
	if i < 0 || i >= len(m.tabs) {
		return
	}
	m.tabs[i].destroy()
	m.removeAt(i)

	if len(m.tabs) == 0 {
		win.DestroyWindow(m.parent)
		return
	}
	if i < m.active {
		m.active--
	}
	if m.active >= len(m.tabs) {
		m.active = len(m.tabs) - 1
	}
	m.Switch(m.active)
}

func (m *TabManager) Resize(content win.RECT) {
	m.lastContent = content
	m.resizeActive()
}

func (m *TabManager) resizeActive() {
	if m.active < 0 || m.active >= len(m.tabs) {
		return
	}
	r := m.lastContent
	win.MoveWindow(m.tabs[m.active].hwnd, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top, true)
	if m.tabs[m.active].ready {
		m.tabs[m.active].chromium.Resize()
	}
}

const maxMessageLen = 64 * 1024

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func isHTTPURL(raw string) bool {
	if len(raw) > maxExternalURLLen {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

type tabMessage struct {
	Type string `json:"type"`
	Data string `json:"data"`
}

func handleTabMessage(tab *Tab, raw string) {
	if len(raw) > maxMessageLen {
		return
	}
	var msg tabMessage
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return
	}
	debugLog("MessageCallback type=%s", msg.Type)
	switch msg.Type {
	case "open_external":
		if tab.kind == kindWeb {
			openExternal(msg.Data)
		}
	case "open_tab":
		if tab.kind == kindWeb && isXURL(msg.Data) && time.Since(tab.lastOpenTab) > 300*time.Millisecond {
			tab.lastOpenTab = time.Now()
			queueOpenTab(msg.Data, tab.profile)
		}
	case "translate":
		if tab.kind == kindWeb {
			var req struct {
				ID   int    `json:"id"`
				Text string `json:"text"`
			}
			if json.Unmarshal([]byte(msg.Data), &req) == nil && time.Since(tab.lastTranslate) > 300*time.Millisecond {
				tab.lastTranslate = time.Now()
				startTranslate(tab, req.ID, req.Text)
			}
		}
	case "translate_open":
		if tab.kind == kindWeb {
			translateText(msg.Data)
		}
	case "selection":
		if tab.kind == kindWeb {
			tab.selection = cleanSelection(msg.Data)
		}
	case "title":
		if tab.kind == kindWeb {
			tab.title = truncateRunes(badgePrefix.ReplaceAllString(msg.Data, ""), 200)
			invalidateBar()
			app.tabs.syncWindowTitle()
		}
	case "zoom":
		switch msg.Data {
		case "in":
			app.tabs.ZoomStep(1)
		case "out":
			app.tabs.ZoomStep(-1)
		case "reset":
			app.tabs.ZoomReset()
		}
	case "url":
		if tab.kind == kindWeb && isHTTPURL(msg.Data) {
			tab.url = msg.Data
			if tab == app.tabs.Active() {
				refreshAddress(false)
			}
		}
	case "badge":
		if n, err := strconv.Atoi(msg.Data); err == nil && n >= 0 && n != tab.badge {
			tab.badge = n
			invalidateBar()
		}
	case "theme_cookie":
		tab.syncWebTheme(msg.Data)

	case "retry":
		tab.retryOffline()
	case "start_nav":
		if tab.kind == kindStart && isXURL(msg.Data) {
			tab.navigateWeb(msg.Data)
			invalidateBar()
		}
	case "open_settings":
		if tab.kind == kindStart {
			win.PostMessage(app.hwnd, wmAppAction, actOpenSettings, 0)
		}
	case "settings_set":
		if tab.kind == kindSettings {
			handleSettingsSet(tab, msg.Data)
		}
	case "settings_action":
		if tab.kind == kindSettings {
			handleSettingsAction(tab, msg.Data)
		}
	}
}

var badgePrefix = regexp.MustCompile(`^\(\d+\)\s*`)

func (m *TabManager) MoveTab(from, to int) {
	if m.embedding || from == to || from < 0 || to < 0 || from >= len(m.tabs) || to >= len(m.tabs) {
		return
	}
	t := m.tabs[from]
	rest := append(append([]*Tab{}, m.tabs[:from]...), m.tabs[from+1:]...)
	m.tabs = append(append(append([]*Tab{}, rest[:to]...), t), rest[to:]...)
	a := m.active
	switch {
	case a == from:
		m.active = to
	case from < a && a <= to:
		m.active--
	case to <= a && a < from:
		m.active++
	}
}
