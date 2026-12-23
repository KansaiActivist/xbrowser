//go:build windows

package main

import (
	_ "embed"
	"time"

	"github.com/lxn/win"
)

//go:embed pages/offline.html
var offlineHTML string

func isNetworkError(status int32) bool {
	switch status {
	case 6, 7, 9, 10, 11, 12, 13:
		return true
	}
	return false
}

func (t *Tab) onNavigationFailed(status int32) {
	if t.closed || t.kind != kindWeb || !isNetworkError(status) {
		return
	}
	if t.pendingURL != "" {
		t.url = t.pendingURL
	}
	debugLog("接続エラーのためオフライン画面を表示 status=%d", status)
	t.kind = kindOffline
	t.badge = 0
	t.loadLocal()
	win.InvalidateRect(app.hwnd, nil, false)
	app.tabs.syncWindowTitle()
	if t == app.tabs.Active() {
		refreshAddress(false)
	}
}

func (t *Tab) retryOffline() {
	if t.kind != kindOffline || time.Since(t.lastRetry) < 2*time.Second {
		return
	}
	t.lastRetry = time.Now()
	target := t.url
	if !isXURL(target) {
		target = homeURL
	}
	t.navigateWeb(target)
	win.InvalidateRect(app.hwnd, nil, false)
}
