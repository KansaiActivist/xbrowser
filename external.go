//go:build windows

package main

import (
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sys/windows"
)

const maxExternalURLLen = 8192

var (
	lastExternalOpen time.Time
	lastExternalURL  string
)

func safeExternalURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxExternalURLLen {
		return "", false
	}
	for _, r := range raw {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", false
	}
	return u.String(), true
}

func openExternal(raw string) {
	target, ok := safeExternalURL(raw)
	if !ok {
		debugLog("外部URLを拒否しました")
		return
	}
	since := time.Since(lastExternalOpen)
	if since < 100*time.Millisecond || (target == lastExternalURL && since < time.Second) {
		return
	}
	lastExternalOpen, lastExternalURL = time.Now(), target
	go shellOpen(target)
}

func shellOpen(target string) {
	defer guardPanic("external")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return
	}
	if err := windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		debugLog("ShellExecuteに失敗したためrundll32を使います err=%v", err)
		if err := exec.Command(system32Path("rundll32.exe"), "url.dll,FileProtocolHandler", target).Start(); err != nil {
			debugLog("外部ブラウザーを起動できません err=%v", err)
		}
	}
}

const maxConfigBytes = 1 << 20

func system32Path(name string) string {
	dir, err := windows.GetSystemDirectory()
	if err != nil || dir == "" {
		return name
	}
	return filepath.Join(dir, name)
}

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("file too large")
	}
	return b, nil
}
