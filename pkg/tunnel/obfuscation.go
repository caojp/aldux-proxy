package tunnel

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"strings"
	"sync"
	"time"
)

var (
	paddingMu     sync.Mutex
	maxPadding    = 512
	heartbeatMin  = 15 * time.Second
	heartbeatMax  = 45 * time.Second
)

type FakeMessage struct {
	Type    string      `json:"type"`
	Content interface{} `json:"content"`
	Timestamp int64     `json:"timestamp"`
}

type StockTicker struct {
	Symbol   string  `json:"symbol"`
	Price    float64 `json:"price"`
	Change   float64 `json:"change"`
	Volume   int64   `json:"volume"`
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
	mu         sync.Mutex
}

func NewObfuscator() *Obfuscator {
	return &Obfuscator{
		enabled:     true,
		paddingProb: 0.3,
		nextPing:   time.Now().Add(randomHeartbeatInterval()),
	}
}

func randomHeartbeatInterval() time.Duration {
	min := int64(heartbeatMin / time.Second)
	max := int64(heartbeatMax / time.Second)
	delta, _ := rand.Int(rand.Reader, big.NewInt(max-min))
	return time.Duration((min + delta.Int64())) * time.Second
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

func GenerateRandomPadding() []byte {
	paddingMu.Lock()
	defer paddingMu.Unlock()

	max := big.NewInt(int64(maxPadding))
	size, _ := rand.Int(rand.Reader, max)
	length := size.Int64()

	padding := make([]byte, length)
	if length > 0 {
		if _, err := rand.Read(padding); err != nil {
			return nil
		}
	}
	return padding
}

func AddPadding(data []byte) ([]byte, error) {
	padding := GenerateRandomPadding()
	if len(padding) == 0 {
		return data, nil
	}

	result := make([]byte, len(data)+len(padding))
	copy(result, data)
	copy(result[len(data):], padding)
	return result, nil
}

func GenerateFakeJSON() string {
	templates := []string{"stock", "chat", "notification", "weather"}

	paddingMu.Lock()
	idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(templates))))
	paddingMu.Unlock()

	template := templates[idx.Int64()]
	timestamp := time.Now().Unix()

	switch template {
	case "stock":
		return generateStockMessage(timestamp)
	case "chat":
		return generateChatMessage(timestamp)
	case "notification":
		return generateNotificationMessage(timestamp)
	case "weather":
		return generateWeatherMessage(timestamp)
	default:
		return generateStockMessage(timestamp)
	}
}

func generateStockMessage(timestamp int64) string {
	symbols := []string{"AAPL", "GOOGL", "MSFT", "AMZN", "TSLA", "META", "NVDA", "AMD"}
	stock := StockTicker{}

	paddingMu.Lock()
	symbolIdx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(symbols))))
	paddingMu.Unlock()

	stock.Symbol = symbols[symbolIdx.Int64()]

	priceBase := map[string]float64{
		"AAPL": 178.50, "GOOGL": 141.80, "MSFT": 378.90, "AMZN": 178.25,
		"TSLA": 248.50, "META": 505.75, "NVDA": 875.30, "AMD": 165.40,
	}
	stock.Price = priceBase[stock.Symbol]

	paddingMu.Lock()
	priceDelta, _ := rand.Int(rand.Reader, big.NewInt(1000))
	paddingMu.Unlock()
	stock.Change = float64(priceDelta.Int64())/1000.0 - 0.5

	paddingMu.Lock()
	volDelta, _ := rand.Int(rand.Reader, big.NewInt(10000000))
	paddingMu.Unlock()
	stock.Volume = 10000000 + volDelta.Int64()

	msg := FakeMessage{
		Type:    "stock_ticker",
		Content: stock,
		Timestamp: timestamp,
	}

	data, _ := json.Marshal(msg)
	return string(data)
}

func generateChatMessage(timestamp int64) string {
	users := []string{"alice", "bob", "charlie", "david", "emma", "frank", "grace", "henry"}
	channels := []string{"general", "random", "tech", "support", "announcements"}
	messages := []string{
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
	}

	msg := ChatMessage{}

	paddingMu.Lock()
	userIdx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(users))))
	msgIdx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(messages))))
	chanIdx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(channels))))
	paddingMu.Unlock()

	msg.User = users[userIdx.Int64()]
	msg.Message = messages[msgIdx.Int64()]
	msg.Channel = channels[chanIdx.Int64()]

	fake := FakeMessage{
		Type:    "chat_message",
		Content: msg,
		Timestamp: timestamp,
	}

	data, _ := json.Marshal(fake)
	return string(data)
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

	paddingMu.Lock()
	idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(notifications))))
	paddingMu.Unlock()

	fake := FakeMessage{
		Type:    "notification",
		Content: map[string]string{"message": notifications[idx.Int64()]},
		Timestamp: timestamp,
	}

	data, _ := json.Marshal(fake)
	return string(data)
}

func generateWeatherMessage(timestamp int64) string {
	cities := []string{"New York", "London", "Tokyo", "Sydney", "Paris", "Berlin"}
	conditions := []string{"sunny", "cloudy", "rainy", "windy", "snowy"}
	temps := []int{15, 18, 22, 25, 28, 30, 12, 8, 5}

	fake := map[string]interface{}{
		"city":        cities[time.Now().Unix()%6],
		"temperature": temps[time.Now().Unix()%9],
		"condition":   conditions[time.Now().Unix()%5],
		"humidity":    45 + time.Now().Unix()%50,
	}

	msg := FakeMessage{
		Type:    "weather_update",
		Content: fake,
		Timestamp: timestamp,
	}

	data, _ := json.Marshal(msg)
	return string(data)
}

func GenerateIdleFrame() string {
	paddingMu.Lock()
	size := 64 + time.Now().UnixNano()%128
	paddingMu.Unlock()

	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		return ""
	}

	return base64.StdEncoding.EncodeToString(data)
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

type FlowShaper struct {
	enabled         bool
	uploadBytes     int64
	downloadBytes   int64
	lastUpdate      time.Time
	mu              sync.RWMutex
}

func NewFlowShaper() *FlowShaper {
	return &FlowShaper{
		enabled:    true,
		lastUpdate: time.Now(),
	}
}

func (fs *FlowShaper) RecordUpload(bytes int64) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.uploadBytes += bytes
	fs.lastUpdate = time.Now()
}

func (fs *FlowShaper) RecordDownload(bytes int64) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.downloadBytes += bytes
	fs.lastUpdate = time.Now()
}

func (fs *FlowShaper) ShouldSendAck() bool {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	elapsed := time.Since(fs.lastUpdate)
	return elapsed > 50*time.Millisecond && elapsed < 200*time.Millisecond
}

func GenerateAckFrame() []byte {
	paddingMu.Lock()
	size := 32 + time.Now().UnixNano()%64
	paddingMu.Unlock()

	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		return data
	}
	return data
}

func ScrambleHTTPHeaders(headers map[string]string) map[string]string {
	userAgents := []string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:121.0) Gecko/20100101 Firefox/121.0",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.2 Safari/605.1.15",
	}

	origins := []string{
		"https://www.google.com",
		"https://www.facebook.com",
		"https://www.amazon.com",
		"https://www.microsoft.com",
		"https://www.github.com",
	}

	acceptLangs := []string{
		"en-US,en;q=0.9",
		"en-GB,en;q=0.9",
		"zh-CN,zh;q=0.9,en;q=0.8",
		"ja,en;q=0.9",
	}

	scrambled := make(map[string]string)
	for k, v := range headers {
		scrambled[k] = v
	}

	paddingMu.Lock()
	uaIdx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(userAgents))))
	originIdx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(origins))))
	langIdx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(acceptLangs))))
	paddingMu.Unlock()

	scrambled["User-Agent"] = userAgents[uaIdx.Int64()]
	scrambled["Origin"] = origins[originIdx.Int64()]
	scrambled["Accept-Language"] = acceptLangs[langIdx.Int64()]

	return scrambled
}

func IsSuspiciousPath(path string) bool {
	suspicious := []string{"/proxy", "/tunnel", "/connect", "/socks", "/vpn", "/ssh", "/teleport"}
	pathLower := strings.ToLower(path)
	for _, s := range suspicious {
		if strings.Contains(pathLower, s) {
			return true
		}
	}
	return false
}
