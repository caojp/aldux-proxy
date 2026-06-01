package proto

type LogEntry_Level int32

const (
	LogEntry_DEBUG LogEntry_Level = 0
	LogEntry_INFO  LogEntry_Level = 1
	LogEntry_WARN  LogEntry_Level = 2
	LogEntry_ERROR LogEntry_Level = 3
	LogEntry_FATAL LogEntry_Level = 4
)

type ConfigUpdate_UpdateType int32

const (
	ConfigUpdate_FULL         ConfigUpdate_UpdateType = 0
	ConfigUpdate_PARTIAL      ConfigUpdate_UpdateType = 1
	ConfigUpdate_USER_ADD     ConfigUpdate_UpdateType = 2
	ConfigUpdate_USER_REMOVE  ConfigUpdate_UpdateType = 3
	ConfigUpdate_USER_UPDATE  ConfigUpdate_UpdateType = 4
)

type RegisterRequest struct {
	NodeId         string            `json:"node_id"`
	NodeName       string            `json:"node_name"`
	Address        string            `json:"address"`
	Port           int32             `json:"port"`
	Location       string            `json:"location"`
	MaxConnections int64             `json:"max_connections"`
	MaxBandwidth   int64             `json:"max_bandwidth"`
	Metadata       map[string]string `json:"metadata"`
}

type RegisterResponse struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	NodeSecret string `json:"node_secret"`
	Config     *Config `json:"config"`
}

type HeartbeatRequest struct {
	NodeId            string  `json:"node_id"`
	Timestamp         int64   `json:"timestamp"`
	ActiveConnections int64   `json:"active_connections"`
	CpuUsage          int64   `json:"cpu_usage"`
	MemoryUsage       int64   `json:"memory_usage"`
	NetworkRx         int64   `json:"network_rx"`
	NetworkTx         int64   `json:"network_tx"`
	LoadAverage       float64 `json:"load_average"`
}

type HeartbeatResponse struct {
	Success         bool   `json:"success"`
	Message         string `json:"message"`
	ServerTimestamp int64  `json:"server_timestamp"`
	ConfigUpdated   bool   `json:"config_updated"`
}

type UserConnection struct {
	Username      string `json:"username"`
	ConnectionId  string `json:"connection_id"`
	RemoteAddr    string `json:"remote_addr"`
	BytesUpload   int64  `json:"bytes_upload"`
	BytesDownload int64  `json:"bytes_download"`
	ConnectTime   int64  `json:"connect_time"`
	LastActive    int64  `json:"last_active"`
}

type TrafficReport struct {
	NodeId        string           `json:"node_id"`
	ReportTime    int64            `json:"report_time"`
	Connections   []*UserConnection `json:"connections"`
	TotalUpload   int64            `json:"total_upload"`
	TotalDownload int64            `json:"total_download"`
	PeriodStart   int64            `json:"period_start"`
	PeriodEnd     int64            `json:"period_end"`
}

type LogEntry struct {
	Level        LogEntry_Level     `json:"level"`
	Message      string            `json:"message"`
	Username     string            `json:"username"`
	ConnectionId string            `json:"connection_id"`
	Timestamp    int64             `json:"timestamp"`
	Module       string            `json:"module"`
	Metadata     map[string]string `json:"metadata"`
}

type LogReport struct {
	NodeId     string      `json:"node_id"`
	ReportTime int64       `json:"report_time"`
	Logs       []*LogEntry `json:"logs"`
}

type ReportResponse struct {
	Success        bool   `json:"success"`
	Message        string `json:"message"`
	ProcessedCount int64  `json:"processed_count"`
}

type ConfigRequest struct {
	NodeId         string `json:"node_id"`
	NodeSecret     string `json:"node_secret"`
	CurrentVersion int64  `json:"current_version"`
}

type Config struct {
	Version               int64             `json:"version"`
	HeartbeatInterval     int64             `json:"heartbeat_interval"`
	TrafficReportInterval int64             `json:"traffic_report_interval"`
	LogReportInterval     int64             `json:"log_report_interval"`
	MaxConnectionsPerUser int64             `json:"max_connections_per_user"`
	SessionTimeout        int64             `json:"session_timeout"`
	EnableEncryption      bool              `json:"enable_encryption"`
	EnableObfuscation     bool              `json:"enable_obfuscation"`
	AllowedCiphers        []string          `json:"allowed_ciphers"`
	Settings              map[string]string `json:"settings"`
}

type ConfigResponse struct {
	Success   bool    `json:"success"`
	Message   string  `json:"message"`
	Config    *Config `json:"config"`
	HasUpdate bool    `json:"has_update"`
}

type KickUserRequest struct {
	NodeId        string   `json:"node_id"`
	Username      string   `json:"username"`
	Reason        string   `json:"reason"`
	KickAll       bool     `json:"kick_all"`
	ConnectionIds []string `json:"connection_ids"`
}

type KickUserResponse struct {
	Success           bool   `json:"success"`
	Message           string `json:"message"`
	KickedConnections int64  `json:"kicked_connections"`
}

type PushConfigRequest struct {
	NodeId     string `json:"node_id"`
	NodeSecret string `json:"node_secret"`
}

type ConfigUpdate struct {
	Type      ConfigUpdate_UpdateType `json:"type"`
	Config    *Config                 `json:"config"`
	Timestamp int64                   `json:"timestamp"`
	Data      map[string]string       `json:"data"`
}

type VerifyTokenRequest struct {
	NodeId   string `json:"node_id"`
	Token    string `json:"token"`
	ClientIp string `json:"client_ip"`
}

type VerifyTokenResponse struct {
	Valid        bool              `json:"valid"`
	Username     string            `json:"username"`
	UserId       int64             `json:"user_id"`
	ExpiresAt    int64             `json:"expires_at"`
	UserMetadata map[string]string `json:"user_metadata"`
	Error        string            `json:"error"`
}

type CheckUserStatusRequest struct {
	Username string `json:"username"`
}

type CheckUserStatusResponse struct {
	Enabled         bool   `json:"enabled"`
	Expired         bool   `json:"expired"`
	TrafficExceeded bool   `json:"traffic_exceeded"`
	TrafficUsed     int64  `json:"traffic_used"`
	TrafficLimit    int64  `json:"traffic_limit"`
	ExpiresAt       int64  `json:"expires_at"`
	Message         string `json:"message"`
}
