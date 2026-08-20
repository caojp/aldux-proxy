package mobile_core

// MobileNodeInfo 节点信息（导出给移动端）
type MobileNodeInfo struct {
	ID       string
	Name     string
	Address  string
	Port     int32
	Location string
	Status   string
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

// MobileLoginResult 登录结果
type MobileLoginResult struct {
	Token     string
	ExpiresAt int64
	User      *MobileUserInfo
	Nodes     []*MobileNodeInfo
}

// VPNStats VPN 统计信息
type VPNStats struct {
	TotalUpload   int64
	TotalDownload int64
	ConnectedAt   int64
	IsActive      bool
}
