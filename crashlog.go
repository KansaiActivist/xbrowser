//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"
)

const maxCrashLogBytes = 256 * 1024

func logCrash(where string, r any) {
	path := filepath.Join(appBaseDir(), "crash.log")
	flags := os.O_APPEND | os.O_CREATE | os.O_WRONLY
	if st, err := os.Stat(path); err == nil && st.Size() > maxCrashLogBytes {
		flags = os.O_TRUNC | os.O_CREATE | os.O_WRONLY
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "[%s] %s: %v\n%s\n", time.Now().Format("2006-01-02 15:04:05"), where, r, debug.Stack())
}

func initCrashOutput() {
	_ = os.MkdirAll(appBaseDir(), 0o755)
	f, err := os.OpenFile(filepath.Join(appBaseDir(), "crash.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	debug.SetCrashOutput(f, debug.CrashOptions{})
}

func guardPanic(where string) {
	if r := recover(); r != nil {
		logCrash(where, r)
	}
}
