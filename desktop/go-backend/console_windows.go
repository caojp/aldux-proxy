//go:build windows

package main

import "golang.org/x/sys/windows"

var (
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	user32            = windows.NewLazySystemDLL("user32.dll")
	procGetConsoleWin = []*windows.LazyProc{
		// Windows 11 26H2 起 GetConsoleWindow 由 kernel32 提供，旧版本在 user32。
		kernel32.NewProc("GetConsoleWindow"),
		user32.NewProc("GetConsoleWindow"),
	}
	procShowWindow  = user32.NewProc("ShowWindow")
	procFreeConsole = kernel32.NewProc("FreeConsole")
)

const swHide = 0

// hideConsoleWindow 隐藏当前进程的控制台窗口。
//
// 提权 helper 由 UAC 以新的 console 创建，会弹出一个黑色窗口；
// 它只需要在后台跑，启动时立即隐藏，避免窗口留在桌面上。
// 不能写死 user32!GetConsoleWindow：Windows 11 26H2 起该导出已移到 kernel32，
// 硬解析失败会让 helper 在连接前直接 panic。所有解析都用 Find 检查，不做 mustFind。
func hideConsoleWindow() {
	if hwnd := consoleWindowHandle(); hwnd != 0 && procShowWindow.Find() == nil {
		_, _, _ = procShowWindow.Call(hwnd, swHide)
		return
	}
	// 兜底：完全脱离控制台，至少不会把黑窗留在桌面上。
	if procFreeConsole.Find() == nil {
		_, _, _ = procFreeConsole.Call()
	}
}

func consoleWindowHandle() uintptr {
	for _, proc := range procGetConsoleWin {
		if proc.Find() != nil {
			continue
		}
		if hwnd, _, _ := proc.Call(); hwnd != 0 {
			return hwnd
		}
	}
	return 0
}
