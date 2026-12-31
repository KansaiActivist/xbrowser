//go:build windows

package main

import "github.com/lxn/win"

func handleShortcut(vk uint) bool {
	if win.GetKeyState(win.VK_CONTROL) >= 0 || win.GetKeyState(win.VK_MENU) < 0 {
		return false
	}
	shift := win.GetKeyState(win.VK_SHIFT) < 0
	post := func(action, arg uintptr) bool {
		win.PostMessage(app.hwnd, wmAppAction, action, arg)
		return true
	}
	switch {
	case vk == 'T' || vk == 'N':
		return post(actNewTab, 0)
	case vk == 'W':
		return post(actCloseTab, 0)
	case vk == win.VK_TAB && shift:
		return post(actCycleTab, ^uintptr(0))
	case vk == win.VK_TAB:
		return post(actCycleTab, 1)
	case vk >= '1' && vk <= '9':
		return post(actSelectTab, uintptr(vk-'1'))
	case vk == 'R':
		return post(actReload, 0)
	case vk == 'L':
		return post(actFocusAddress, 0)
	case vk == 'D' && shift:
		return post(actToggleTheme, 0)
	case vk == 0xBC:
		return post(actOpenSettings, 0)
	case vk == 0xBB || vk == 0x6B:
		app.tabs.ZoomStep(1)
		return true
	case vk == 0xBD || vk == 0x6D:
		app.tabs.ZoomStep(-1)
		return true
	case vk == '0' || vk == 0x60:
		app.tabs.ZoomReset()
		return true
	}
	return false
}

func (c *ChromeWindow) reloadActive() {
	t := c.tabs.Active()
	switch t.kind {
	case kindOffline:
		t.retryOffline()
	case kindWeb:
		t.Eval("location.reload()")
	default:
		if t.ready {
			t.loadLocal()
		}
	}
}

func (c *ChromeWindow) cycleTab(step int) {
	if n := len(c.tabs.tabs); n > 1 {
		c.tabs.Switch((c.tabs.active + step + n) % n)
	}
}

func (c *ChromeWindow) selectTab(i int) {
	n := len(c.tabs.tabs)
	if i == 8 {
		i = n - 1
	}
	if i >= 0 && i < n {
		c.tabs.Switch(i)
	}
}
