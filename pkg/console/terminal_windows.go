//go:build windows

package console

import (
	"os"

	"golang.org/x/sys/windows"
)

// enableVirtualTerminal 在 Windows 控制台启用 ANSI 转义序列处理。
// 句柄不是控制台（已重定向到文件/管道）时返回 false。
func enableVirtualTerminal() bool {
	handle := windows.Handle(os.Stdout.Fd())

	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return false
	}
	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
		return true
	}
	return windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
