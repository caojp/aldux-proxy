package proxy

import "net"

// UnspecifiedHost 表示「未绑定地址」，用于各类失败应答。
const UnspecifiedHost = "0.0.0.0"

// Reply 发送一条 SOCKS5 应答。
//
// 各调用点此前都要手写 &Response{Version: Version, Reply: ..., BndAddr: "0.0.0.0",
// BndPort: 0}，字段一多就容易漏填版本号或绑定端口。
func Reply(conn net.Conn, reply byte, bndAddr string, bndPort uint16) error {
	return WriteResponse(conn, &Response{
		Version: Version,
		Reply:   reply,
		BndAddr: bndAddr,
		BndPort: bndPort,
	})
}

// ReplyFailure 发送一条不带绑定地址的失败应答，忽略写入错误
// （连接多半已经不可用，再向上层报错也没有补救手段）。
func ReplyFailure(conn net.Conn, reply byte) {
	_ = Reply(conn, reply, UnspecifiedHost, 0)
}
