//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	slotQueryInterface   = 0
	slotRelease          = 2
	slotGetProfile       = 105
	slotAddExtension     = 22
	slotGetExtensions    = 23
	slotExtListCount     = 3
	slotExtListValue     = 4
	slotExtID            = 3
	slotExtRemove        = 5
	slotExtIsEnabled     = 6
	slotExtEnable        = 7
	maxExtensions        = 20
	maxInstalledExtItems = 100
)

var (
	iidWebView13 = windows.GUID{Data1: 0xf75f09a8, Data2: 0x667e, Data3: 0x4983, Data4: [8]byte{0x88, 0xd6, 0xc8, 0x77, 0x3f, 0x31, 0x5e, 0x84}}
	iidProfile7  = windows.GUID{Data1: 0x7b4c7906, Data2: 0xa1aa, Data3: 0x4cb4, Data4: [8]byte{0xb7, 0x23, 0xdb, 0x09, 0xf8, 0x13, 0xd5, 0x41}}

	extensionsActive bool
	extSynced        = map[string]bool{}
)

type ExtEntry struct {
	Path    string `json:"path"`
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Hash    string `json:"hash"`
	Enabled bool   `json:"enabled"`
	Removed bool   `json:"removed,omitempty"`
	Hidden  bool   `json:"hidden,omitempty"`
	failed  bool
}

type extManifest struct {
	ManifestVersion int      `json:"manifest_version"`
	Name            string   `json:"name"`
	DefaultLocale   string   `json:"default_locale"`
	Permissions     []any    `json:"permissions"`
	HostPermissions []string `json:"host_permissions"`
	ContentScripts  []struct {
		Matches []string `json:"matches"`
	} `json:"content_scripts"`
}

func readExtManifest(dir string) (extManifest, string, bool) {
	var m extManifest
	b, err := readLimited(filepath.Join(dir, "manifest.json"), maxConfigBytes)
	if err != nil {
		return m, "", false
	}
	sum := sha256.Sum256(b)
	text := strings.TrimPrefix(string(b), "\ufeff")
	if json.Unmarshal([]byte(text), &m) != nil || (m.ManifestVersion != 2 && m.ManifestVersion != 3) {
		return m, "", false
	}
	m.Name = localizedName(dir, m.Name, m.DefaultLocale)
	if m.Name == "" || strings.HasPrefix(m.Name, "__MSG_") {
		m.Name = filepath.Base(dir)
	}
	m.Name = truncateRunes(m.Name, 80)
	return m, hex.EncodeToString(sum[:]), true
}

var localePattern = regexp.MustCompile(`^[A-Za-z]{2,3}([_-][A-Za-z0-9]{2,4})?$`)

func localizedName(dir, name, locale string) string {
	if !strings.HasPrefix(name, "__MSG_") || !strings.HasSuffix(name, "__") || !localePattern.MatchString(locale) {
		return name
	}
	key := strings.TrimSuffix(strings.TrimPrefix(name, "__MSG_"), "__")
	b, err := readLimited(filepath.Join(dir, "_locales", locale, "messages.json"), maxConfigBytes)
	if err != nil {
		return name
	}
	var msgs map[string]struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &msgs) != nil {
		return name
	}
	for k, v := range msgs {
		if strings.EqualFold(k, key) && v.Message != "" {
			return v.Message
		}
	}
	return name
}

func extPermissionText(m extManifest) string {
	var list []string
	seen := map[string]bool{}
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			list = append(list, s)
		}
	}
	for _, p := range m.Permissions {
		if s, ok := p.(string); ok {
			add(s)
		}
	}
	for _, s := range m.HostPermissions {
		add(s)
	}
	for _, c := range m.ContentScripts {
		for _, s := range c.Matches {
			add(s)
		}
	}
	if len(list) == 0 {
		return "-"
	}
	return truncateRunes(strings.Join(list, ", "), 600)
}

func findExtension(path string) *ExtEntry {
	for i := range cfg.Extensions {
		if strings.EqualFold(cfg.Extensions[i].Path, path) {
			return &cfg.Extensions[i]
		}
	}
	return nil
}

func confirmExtension(m extManifest) bool {
	text, _ := windows.UTF16PtrFromString(strings.ReplaceAll(T("ext_confirm", m.Name, extPermissionText(m)), "\x00", ""))
	title, _ := windows.UTF16PtrFromString(T("ext_confirm_title"))
	return win.MessageBox(app.hwnd, text, title, win.MB_YESNO|win.MB_ICONWARNING|win.MB_DEFBUTTON2) == win.IDYES
}

func addExtensionFolder(tab *Tab, dir string) {
	m, hash, ok := readExtManifest(dir)
	if !ok {
		tab.toast(T("toast_ext_bad"))
		return
	}
	if findExtension(dir) == nil && len(extensionStates()) >= maxExtensions {
		tab.toast(T("toast_ext_limit"))
		return
	}
	if !confirmExtension(m) {
		return
	}
	e := ExtEntry{Path: dir, Name: m.Name, Hash: hash, Enabled: true}
	if old := findExtension(dir); old != nil {
		e.ID, e.Hidden = old.ID, old.Hidden
		*old = e
	} else {
		cfg.Extensions = append(cfg.Extensions, e)
	}
	saveConfig()
	syncAllExtensions()
}

func setExtensionEnabled(path string, on bool) {
	e := findExtension(path)
	if e == nil || e.Removed {
		return
	}
	if on {
		if _, hash, ok := readExtManifest(e.Path); !ok || hash != e.Hash {
			return
		}
	}
	e.Enabled, e.failed = on, false
	saveConfig()
	syncAllExtensions()
}

func setExtensionHidden(path string, hidden bool) {
	e := findExtension(path)
	if e == nil || e.Removed {
		return
	}
	e.Hidden = hidden
	saveConfig()
	refreshExtensionUI()
}

func removeExtension(path string) {
	e := findExtension(path)
	if e == nil {
		return
	}
	e.Removed, e.Enabled = true, false
	if e.ID == "" {
		kept := cfg.Extensions[:0]
		for _, x := range cfg.Extensions {
			if !x.Removed || x.ID != "" {
				kept = append(kept, x)
			}
		}
		cfg.Extensions = kept
	}
	saveConfig()
	syncAllExtensions()
}

func extensionStates() []map[string]any {
	list := []map[string]any{}
	for _, e := range cfg.Extensions {
		if e.Removed {
			continue
		}
		_, hash, ok := readExtManifest(e.Path)
		popup, options := "", ""
		if ok && e.Enabled && hash == e.Hash && extensionsActive && e.ID != "" {
			popup, options, _ = readExtUI(e.Path)
		}
		list = append(list, map[string]any{
			"hasPopup": popup != "", "hasOptions": options != "",
			"path": e.Path, "name": e.Name, "enabled": e.Enabled, "hidden": e.Hidden,
			"missing": !ok, "changed": ok && hash != e.Hash, "failed": e.failed,
		})
	}
	return list
}

func syncAllExtensions() {
	extSynced = map[string]bool{}
	for _, t := range app.tabs.tabs {
		syncExtensions(t)
	}
	closeExtWindow()
	refreshExtensionUI()
}

func queryInterface(obj uintptr, iid *windows.GUID) uintptr {
	var out uintptr
	if hr := comCall(obj, slotQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))); int32(hr) < 0 {
		return 0
	}
	return out
}

func extensionProfile(t *Tab) uintptr {
	wv := t.chromium.GetWebView()
	if wv == nil {
		return 0
	}
	wv13 := queryInterface(uintptr(unsafe.Pointer(wv)), &iidWebView13)
	if wv13 == 0 {
		return 0
	}
	defer comCall(wv13, slotRelease)
	var profile uintptr
	if hr := comCall(wv13, slotGetProfile, uintptr(unsafe.Pointer(&profile))); int32(hr) < 0 || profile == 0 {
		return 0
	}
	defer comCall(profile, slotRelease)
	return queryInterface(profile, &iidProfile7)
}

func startComCall(obj uintptr, slot int, done func(errCode, result uintptr), args ...uintptr) bool {
	var addr uintptr
	o := &comObject{vtbl: comVtblInit()}
	o.fn = func(errCode, result uintptr) uintptr {
		done(errCode, result)
		retireCom(addr)
		return 0
	}
	o.pin.Pin(o)
	addr = uintptr(unsafe.Pointer(o))
	comObjects[addr] = o
	if hr := comCall(obj, slot, append(args, addr)...); int32(hr) < 0 {
		debugLog("拡張機能の呼び出しに失敗 hr=%08x", uint32(hr))
		retireCom(addr)
		return false
	}
	return true
}

func extensionID(ext uintptr) string {
	var p *uint16
	if hr := comCall(ext, slotExtID, uintptr(unsafe.Pointer(&p))); int32(hr) < 0 || p == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16PtrToString(p)
}

func syncExtensions(t *Tab) {
	if !extensionsActive || !t.ready || t.closed || t.chromium == nil {
		return
	}
	dir := t.chromium.DataPath
	if extSynced[dir] || len(cfg.Extensions) == 0 {
		return
	}
	profile := extensionProfile(t)
	if profile == 0 {
		debugLog("このWebView2ランタイムは拡張機能に対応していません")
		return
	}
	extSynced[dir] = true
	started := startComCall(profile, slotGetExtensions, func(errCode, list uintptr) {
		defer comCall(profile, slotRelease)
		if int32(errCode) < 0 || list == 0 {
			delete(extSynced, dir)
			return
		}
		reconcileExtensions(dir, profile, list)
	})
	if !started {
		comCall(profile, slotRelease)
		delete(extSynced, dir)
	}
}

func reconcileExtensions(dir string, profile, list uintptr) {
	var count uint32
	comCall(list, slotExtListCount, uintptr(unsafe.Pointer(&count)))
	installed := map[string]bool{}
	for i := uint32(0); i < count && i < maxInstalledExtItems; i++ {
		var ext uintptr
		if hr := comCall(list, slotExtListValue, uintptr(i), uintptr(unsafe.Pointer(&ext))); int32(hr) < 0 || ext == 0 {
			continue
		}
		id := extensionID(ext)
		for _, e := range cfg.Extensions {
			if id == "" || e.ID != id {
				continue
			}
			installed[id] = true
			if e.Removed {
				startComCall(ext, slotExtRemove, func(_, _ uintptr) {})
				break
			}
			var on int32
			comCall(ext, slotExtIsEnabled, uintptr(unsafe.Pointer(&on)))
			_, hash, ok := readExtManifest(e.Path)
			want := e.Enabled && ok && hash == e.Hash
			if (on != 0) != want {
				flag := uintptr(0)
				if want {
					flag = 1
				}
				startComCall(ext, slotExtEnable, func(_, _ uintptr) {}, flag)
			}
			break
		}
		comCall(ext, slotRelease)
	}
	for _, e := range cfg.Extensions {
		done, updated := reinstallFor[e.Path]
		reinstall := updated && !done[dir]
		if e.Removed || !e.Enabled || (installed[e.ID] && !reinstall) {
			continue
		}
		if _, hash, ok := readExtManifest(e.Path); !ok || hash != e.Hash {
			continue
		}
		if updated {
			done[dir] = true
		}
		installExtension(profile, e.Path)
	}
}

func installExtension(profile uintptr, path string) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	started := startComCall(profile, slotAddExtension, func(errCode, ext uintptr) {
		e := findExtension(path)
		if e == nil {
			return
		}
		e.failed = int32(errCode) < 0 || ext == 0
		if e.failed {
			debugLog("拡張機能を追加できません hr=%08x", uint32(errCode))
		} else {
			e.ID = extensionID(ext)
			saveConfig()
		}
		refreshExtensionUI()
		app.tabs.pushStateAll()
	}, uintptr(unsafe.Pointer(p)))
	if e := findExtension(path); !started && e != nil {
		e.failed = true
		app.tabs.pushStateAll()
	}
}
