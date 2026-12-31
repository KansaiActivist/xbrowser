//go:build windows

package main

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lxn/win"
)

var (
	storeBusy    bool
	storeDone    = make(chan storeResult, 1)
	reinstallFor = map[string]map[string]bool{}
)

type storeResult struct {
	tab     *Tab
	id      string
	staging string
	err     error
}

var storeClient = &http.Client{
	Timeout: 2 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 || !storeHostAllowed(req.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

func storeHostAllowed(u *url.URL) bool {
	if u.Scheme == "http" {
		return hostMatches(u.Hostname(), []string{"delivery.mp.microsoft.com"})
	}
	return u.Scheme == "https" &&
		hostMatches(u.Hostname(), []string{"google.com", "googleusercontent.com", "microsoft.com"})
}

func managedExtensionDir() string { return filepath.Join(appBaseDir(), "extensions") }

func isManagedExtension(path string) bool {
	return strings.EqualFold(filepath.Dir(path), managedExtensionDir())
}

func cleanManagedExtensions() {
	entries, err := os.ReadDir(managedExtensionDir())
	if err != nil {
		return
	}
	keep := map[string]bool{}
	for _, e := range cfg.Extensions {
		if !e.Removed && isManagedExtension(e.Path) {
			keep[strings.ToLower(filepath.Base(e.Path))] = true
		}
	}
	for _, e := range entries {
		if !keep[strings.ToLower(e.Name())] {
			_ = os.RemoveAll(filepath.Join(managedExtensionDir(), e.Name()))
		}
	}
}

func downloadCRX(store, id string) ([]byte, error) {
	stores := []string{store}
	if store == "" {
		stores = []string{storeChrome, storeEdge}
	}
	var last error
	for _, s := range stores {
		data, err := fetchCRX(crxDownloadURL(s, id))
		if err == nil {
			return data, nil
		}
		last = err
	}
	return nil, last
}

func fetchCRX(u string) ([]byte, error) {
	resp, err := storeClient.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errCRXFormat
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCRXBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > maxCRXBytes {
		return nil, errCRXFormat
	}
	return data, nil
}

func fetchExtension(store, id string) (string, error) {
	data, err := downloadCRX(store, id)
	if err != nil {
		return "", err
	}
	archive, pub, err := verifyCRX(data, id)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(managedExtensionDir(), 0o755); err != nil {
		return "", err
	}
	staging, err := os.MkdirTemp(managedExtensionDir(), "staging-")
	if err != nil {
		return "", err
	}
	err = unpackExtension(archive, staging)
	if err == nil {
		err = setManifestKey(staging, pub)
	}
	if err != nil {
		_ = os.RemoveAll(staging)
		return "", err
	}
	return staging, nil
}

func startStoreInstall(tab *Tab, input string) {
	store, id, ok := parseStoreInput(input)
	if !ok {
		tab.toast(T("toast_store_input"))
		return
	}
	if storeBusy {
		tab.toast(T("toast_store_busy"))
		return
	}
	storeBusy = true
	tab.toast(T("toast_store_start"))
	hwnd := app.hwnd
	go func() {
		defer guardPanic("store")
		res := storeResult{tab: tab, id: id}
		res.staging, res.err = fetchExtension(store, id)
		storeDone <- res
		win.PostMessage(hwnd, wmAppAction, actStoreDone, 0)
	}()
}

func deliverStoreResult() {
	select {
	case r := <-storeDone:
		finishStoreInstall(r)
		storeBusy = false
		app.tabs.pushStateAll()
	default:
	}
}

func (m *TabManager) toastIfOpen(tab *Tab, text string) {
	if m.indexOf(tab) >= 0 && tab.ready {
		tab.toast(text)
	}
}

func finishStoreInstall(r storeResult) {
	if r.err != nil {
		debugLog("ストアからの取得に失敗 err=%v", r.err)
		app.tabs.toastIfOpen(r.tab, T("toast_store_fail"))
		return
	}
	defer os.RemoveAll(r.staging)
	m, _, ok := readExtManifest(r.staging)
	if !ok {
		app.tabs.toastIfOpen(r.tab, T("toast_ext_bad"))
		return
	}
	dir := filepath.Join(managedExtensionDir(), r.id)
	if findExtension(dir) == nil && len(extensionStates()) >= maxExtensions {
		app.tabs.toastIfOpen(r.tab, T("toast_ext_limit"))
		return
	}
	if !confirmExtension(m) {
		return
	}
	old := r.staging + "-old"
	hadOld := os.Rename(dir, old) == nil
	if err := os.Rename(r.staging, dir); err != nil {
		debugLog("拡張機能を配置できません err=%v", err)
		if hadOld {
			_ = os.Rename(old, dir)
		}
		app.tabs.toastIfOpen(r.tab, T("toast_store_fail"))
		return
	}
	if hadOld {
		_ = os.RemoveAll(old)
	}
	_, hash, ok := readExtManifest(dir)
	if !ok {
		return
	}
	hidden := false
	kept := cfg.Extensions[:0]
	for _, e := range cfg.Extensions {
		if e.ID != r.id && !strings.EqualFold(e.Path, dir) {
			kept = append(kept, e)
		} else if !e.Removed {
			hidden = e.Hidden
		}
	}
	cfg.Extensions = append(kept, ExtEntry{Path: dir, ID: r.id, Name: m.Name, Hash: hash, Enabled: true, Hidden: hidden})
	saveConfig()
	reinstallFor[dir] = map[string]bool{}
	syncAllExtensions()
	app.tabs.toastIfOpen(r.tab, T("toast_store_done", m.Name))
}
