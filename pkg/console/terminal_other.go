//go:build !windows

package console

// enableVirtualTerminal 在类 Unix 系统上无需额外处理，终端默认支持 ANSI 转义序列。
func enableVirtualTerminal() bool {
	return true
}
