//go:build !windows

package main

// hideConsoleWindow 在非 Windows 平台无控制台窗口可隐藏。
func hideConsoleWindow() {}
