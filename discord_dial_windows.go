//go:build windows

package main

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/windows"
)

type pipeFile struct{ *os.File }

func (p pipeFile) cancelIO() {
	_ = windows.CancelIoEx(windows.Handle(p.Fd()), nil)
}

func dialDiscord() (io.ReadWriteCloser, error) {
	var last error
	for i := 0; i < 10; i++ {
		f, err := os.OpenFile(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i), os.O_RDWR, 0)
		if err == nil {
			return pipeFile{f}, nil
		}
		last = err
	}
	return nil, last
}
