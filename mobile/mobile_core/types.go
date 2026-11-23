package mobile_core

// MobileNodeInfo 节点信息（导出给移动端）
//
// json 标签保证序列化为 JSON 时字段名为小写（id/name/...），
// 与 Flutter 端 Node.fromMap 读取的键保持一致。gomobile 生成 getter
// 时使用 Go 字段名（getID/getName 等），json 标签不影响绑定。
type MobileNodeInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Port     int32  `json:"port"`
	Location string `json:"location"`
	Status   string `json:"status"`
}

// MobileUserInfo 用户信息（导出给移动端）
type MobileUserInfo struct {
	ID           int64
	Username     string
	Email        string
	TrafficTotal int64
	TrafficUsed  int64
	Enabled      bool
	ExpiresAt    int64 // Unix 时间戳
}

// MobileCaptcha 滑块验证码挑战（导出给移动端）
//
// Background / Slider 为服务端返回的图片数据（data URL 或 base64），
// Flutter 直接解码渲染；SliderX/Y/Width/Height 用于拼图定位。
type MobileCaptcha struct {
	CaptchaID    string
	Background   string
	Slider       string
	SliderX      int32
	SliderY      int32
	SliderWidth  int32
	SliderHeight int32
}

// MobileLoginResult 登录结果
//
// Nodes 为 JSON 字符串：序列化后的 []MobileNodeInfo 数组。
// 原因是 gomobile 不导出 []*Struct 类型的字段/返回值，改用 JSON 字符串
// 绕过该限制，移动端解析 JSON 即可还原节点列表。
type MobileLoginResult struct {
	Token     string
	ExpiresAt int64
	User      *MobileUserInfo
	Nodes     string // JSON: [{"id":...,"name":...,"port":...,"address":...,"location":...,"status":...}, ...]
}

// VPNStats VPN 统计信息
type VPNStats struct {
	TotalUpload   int64
	TotalDownload int64
	ConnectedAt   int64
	IsActive      bool
}
