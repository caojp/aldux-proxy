package tunnel

import (
	"encoding/base64"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	maxPadding   = 512
	heartbeatMin = 15 * time.Second
	heartbeatMax = 45 * time.Second
)

type FakeMessage struct {
	Type      string      `json:"type"`
	Content   interface{} `json:"content"`
	Timestamp int64       `json:"timestamp"`
}

type StockTicker struct {
	Symbol string  `json:"symbol"`
	Price  float64 `json:"price"`
	Change float64 `json:"change"`
	Volume int64   `json:"volume"`
}

type ChatMessage struct {
	User    string `json:"user"`
	Message string `json:"message"`
	Channel string `json:"channel"`
}

type Obfuscator struct {
	enabled     bool
	paddingProb float64
	nextPing    time.Time
	mu          sync.Mutex
}

func NewObfuscator() *Obfuscator {
	return &Obfuscator{
		enabled:     true,
		paddingProb: 0.3,
		nextPing:    time.Now().Add(randomHeartbeatInterval()),
	}
}

// randomHeartbeatInterval 在 [heartbeatMin, heartbeatMax) 内随机取一个心跳间隔（整秒）。
func randomHeartbeatInterval() time.Duration {
	minSeconds := int64(heartbeatMin / time.Second)
	maxSeconds := int64(heartbeatMax / time.Second)

	return time.Duration(minSeconds+int64(randIndex(int(maxSeconds-minSeconds)))) * time.Second
}

func (o *Obfuscator) ShouldSendHeartbeat() bool {
	o.mu.Lock()
	defer o.mu.Unlock()

	now := time.Now()
	if now.After(o.nextPing) {
		o.nextPing = now.Add(randomHeartbeatInterval())
		return true
	}
	return false
}

func (o *Obfuscator) GetHeartbeatInterval() time.Duration {
	return randomHeartbeatInterval()
}

// GenerateRandomPadding 生成 0 ~ maxPadding 字节的随机填充。
func GenerateRandomPadding() []byte {
	padding, err := randBytes(randIndex(maxPadding))
	if err != nil {
		return nil
	}
	return padding
}

// AddPadding 在 data 之后追加随机填充。
//
// 始终返回新分配的切片：直接 append 到入参可能在容量足够时就地改写调用方的数据。
func AddPadding(data []byte) ([]byte, error) {
	padding := GenerateRandomPadding()
	if len(padding) == 0 {
		return data, nil
	}

	result := make([]byte, 0, len(data)+len(padding))
	result = append(result, data...)
	result = append(result, padding...)
	return result, nil
}

// GenerateFakeJSON 随机挑一种伪装消息模板并序列化。
func GenerateFakeJSON() string {
	timestamp := time.Now().Unix()

	switch randIndex(4) {
	case 1:
		return generateChatMessage(timestamp)
	case 2:
		return generateNotificationMessage(timestamp)
	case 3:
		return generateWeatherMessage(timestamp)
	default:
		return generateStockMessage(timestamp)
	}
}

var stockPrices = map[string]float64{
	"AAPL": 178.50, "GOOGL": 141.80, "MSFT": 378.90, "AMZN": 178.25,
	"TSLA": 248.50, "META": 505.75, "NVDA": 875.30, "AMD": 165.40,
}

func generateStockMessage(timestamp int64) string {
	symbol := pick([]string{"AAPL", "GOOGL", "MSFT", "AMZN", "TSLA", "META", "NVDA", "AMD"})

	stock := StockTicker{
		Symbol: symbol,
		Price:  stockPrices[symbol],
		// 涨跌幅落在 [-0.5, +0.5)
		Change: float64(randIndex(1000))/1000.0 - 0.5,
		Volume: 10000000 + int64(randIndex(10000000)),
	}

	return string(mustMarshalJSON(FakeMessage{
		Type:      "stock_ticker",
		Content:   stock,
		Timestamp: timestamp,
	}))
}

func generateChatMessage(timestamp int64) string {
	msg := ChatMessage{
		User:    pick([]string{"alice", "bob", "charlie", "david", "emma", "frank", "grace", "henry"}),
		Channel: pick([]string{"general", "random", "tech", "support", "announcements"}),
		Message: pick([]string{
			"Has anyone seen the latest release notes?",
			"The meeting has been rescheduled to 3pm",
			"Great work on the new feature!",
			"Could someone help with the deployment?",
			"I'll review the PR shortly",
			"The build is passing now",
			"Thanks for the update",
			"Looking into the issue now",
			"New version deployed successfully",
			"Anyone available for a quick call?",
		}),
	}

	return string(mustMarshalJSON(FakeMessage{
		Type:      "chat_message",
		Content:   msg,
		Timestamp: timestamp,
	}))
}

func generateNotificationMessage(timestamp int64) string {
	notifications := []string{
		"New message received",
		"Task completed successfully",
		"System update available",
		"Your report is ready",
		"New comment on your post",
		"Subscription renewed",
	}

	return string(mustMarshalJSON(FakeMessage{
		Type:      "notification",
		Content:   map[string]string{"message": pick(notifications)},
		Timestamp: timestamp,
	}))
}

func generateWeatherMessage(timestamp int64) string {
	weather := map[string]interface{}{
		"city":        pick([]string{"New York", "London", "Tokyo", "Sydney", "Paris", "Berlin"}),
		"temperature": pick([]int{15, 18, 22, 25, 28, 30, 12, 8, 5}),
		"condition":   pick([]string{"sunny", "cloudy", "rainy", "windy", "snowy"}),
		"humidity":    45 + randIndex(50),
	}

	return string(mustMarshalJSON(FakeMessage{
		Type:      "weather_update",
		Content:   weather,
		Timestamp: timestamp,
	}))
}

// GenerateIdleFrame 生成一个随机长度的 base64 空闲帧。
func GenerateIdleFrame() string {
	data, err := randBytes(64 + int(time.Now().UnixNano()%128))
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(data)
}

// GenerateAckFrame 生成一个随机长度的 ACK 帧。
func GenerateAckFrame() []byte {
	data, _ := randBytes(32 + int(time.Now().UnixNano()%64))
	return data
}

func GenerateFakeHTMLPage() string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Welcome - Nginx</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 0; padding: 20px; background: #f5f5f5; }
        .container { max-width: 800px; margin: 50px auto; background: white; padding: 40px; border-radius: 8px; box-shadow: 0 2px 10px rgba(0,0,0,0.1); }
        h1 { color: #333; margin-bottom: 20px; }
        p { color: #666; line-height: 1.6; }
        .status { display: inline-block; padding: 5px 15px; background: #4CAF50; color: white; border-radius: 4px; font-size: 14px; }
    </style>
</head>
<body>
    <div class="container">
        <h1>Welcome to Nginx!</h1>
        <p>If you see this page, the nginx web server is successfully installed and working.</p>
        <p>Further configuration is required.</p>
        <p>For online documentation and support please refer to <a href="http://nginx.org/">nginx.org</a>.</p>
        <p><span class="status">Server Running</span></p>
    </div>
</body>
</html>`
}

func GenerateFakeNginx404() string {
	return `<!DOCTYPE html>
<html>
<head>
<title>404 Not Found - Nginx</title>
<style>
    body { font-family: 'Nimbus Sans', Arial, sans-serif; margin: 0; padding: 0; background: #f5f5f5; }
    .error { width: 400px; margin: 100px auto; background: white; padding: 40px; border-radius: 4px; box-shadow: 0 2px 10px rgba(0,0,0,0.1); text-align: center; }
    h1 { font-size: 72px; font-weight: normal; color: #888; margin: 0 0 20px; }
    p { color: #666; font-size: 14px; margin: 10px 0; }
    .info { color: #999; font-size: 12px; }
</style>
</head>
<body>
    <div class="error">
        <h1>404</h1>
        <p>The page you are looking for could not be found.</p>
        <p class="info">nginx/1.24.0</p>
    </div>
</body>
</html>`
}

// FlowShaper 按收发字节数推断当前是否处于「需要回 ACK」的节奏。
type FlowShaper struct {
	enabled       bool
	uploadBytes   int64
	downloadBytes int64
	lastUpdate    time.Time
	mu            sync.RWMutex
}

func NewFlowShaper() *FlowShaper {
	return &FlowShaper{
		enabled:    true,
		lastUpdate: time.Now(),
	}
}

func (fs *FlowShaper) RecordUpload(bytes int64) {
	fs.record(&fs.uploadBytes, bytes)
}

func (fs *FlowShaper) RecordDownload(bytes int64) {
	fs.record(&fs.downloadBytes, bytes)
}

// record 累加计数并刷新时间戳；两个 Record* 此前只有目标字段不同。
func (fs *FlowShaper) record(counter *int64, bytes int64) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	*counter += bytes
	fs.lastUpdate = time.Now()
}

func (fs *FlowShaper) ShouldSendAck() bool {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	elapsed := time.Since(fs.lastUpdate)
	return elapsed > 50*time.Millisecond && elapsed < 200*time.Millisecond
}

// ScrambleHTTPHeaders 复制入参并覆盖若干易识别的头部，使其更像普通浏览器请求。
func ScrambleHTTPHeaders(headers map[string]string) map[string]string {
	scrambled := make(map[string]string, len(headers)+3)
	maps.Copy(scrambled, headers)

	scrambled["User-Agent"] = pick([]string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:121.0) Gecko/20100101 Firefox/121.0",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.2 Safari/605.1.15",
	})

	scrambled["Origin"] = pick([]string{
		"https://www.google.com",
		"https://www.facebook.com",
		"https://www.amazon.com",
		"https://www.microsoft.com",
		"https://www.github.com",
	})

	scrambled["Accept-Language"] = pick([]string{
		"en-US,en;q=0.9",
		"en-GB,en;q=0.9",
		"zh-CN,zh;q=0.9,en;q=0.8",
		"ja,en;q=0.9",
	})

	return scrambled
}

// suspiciousPathKeywords 命中即视为可疑的路径关键字。
var suspiciousPathKeywords = []string{"/proxy", "/tunnel", "/connect", "/socks", "/vpn", "/ssh", "/teleport"}

func IsSuspiciousPath(path string) bool {
	pathLower := strings.ToLower(path)
	return slices.ContainsFunc(suspiciousPathKeywords, func(keyword string) bool {
		return strings.Contains(pathLower, keyword)
	})
}
