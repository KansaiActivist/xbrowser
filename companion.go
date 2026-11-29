//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

const discordRPCExe = "xbrowser-discord-rpc.exe"

func startCompanions() {
	exe := detectedExe()
	if exe == "" {
		return
	}
	dir := filepath.Dir(exe)
	for _, p := range []string{filepath.Join(dir, discordRPCExe), filepath.Join(dir, "discord-rpc", discordRPCExe)} {
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			continue
		}
		cmd := exec.Command(p)
		cmd.Dir = filepath.Dir(p)
		if err := cmd.Start(); err != nil {
			debugLog("Discord連携を起動できません err=%v", err)
			return
		}
		_ = cmd.Process.Release()
		return
	}
}
