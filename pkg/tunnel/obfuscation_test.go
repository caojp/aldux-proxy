package tunnel

import (
	"strings"
	"testing"
	"time"
)

func TestNewObfuscator(t *testing.T) {
	o := NewObfuscator()
	if o == nil {
		t.Fatal("obfuscator should not be nil")
	}

	if !o.enabled {
		t.Error("obfuscator should be enabled by default")
	}

	if o.paddingProb != 0.3 {
		t.Errorf("expected paddingProb 0.3, got %f", o.paddingProb)
	}
}

func TestObfuscatorShouldSendHeartbeat(t *testing.T) {
	o := &Obfuscator{
		enabled:     true,
		paddingProb: 0.3,
		nextPing:    time.Now().Add(-time.Hour),
	}

	if !o.ShouldSendHeartbeat() {
		t.Error("should send heartbeat when time has passed")
	}

	o.nextPing = time.Now().Add(time.Hour)
	if o.ShouldSendHeartbeat() {
		t.Error("should not send heartbeat when time hasn't passed")
	}
}

func TestObfuscatorGetHeartbeatInterval(t *testing.T) {
	o := NewObfuscator()
	interval := o.GetHeartbeatInterval()

	if interval < heartbeatMin || interval > heartbeatMax {
		t.Errorf("heartbeat interval should be between %v and %v, got %v", heartbeatMin, heartbeatMax, interval)
	}
}

func TestGenerateRandomPadding(t *testing.T) {
	padding := GenerateRandomPadding()

	if len(padding) > maxPadding {
		t.Errorf("padding length %d exceeds maxPadding %d", len(padding), maxPadding)
	}
}

func TestAddPadding(t *testing.T) {
	original := []byte("hello world")

	withPadding, err := AddPadding(original)
	if err != nil {
		t.Fatalf("failed to add padding: %v", err)
	}

	if len(withPadding) < len(original) {
		t.Error("padded data should be at least as long as original")
	}
}

func TestAddPaddingEmpty(t *testing.T) {
	original := []byte("hello")
	withPadding, _ := AddPadding(original)

	if len(withPadding) < len(original) {
		t.Error("padded data should be at least as long as original")
	}
}

func TestGenerateFakeJSON(t *testing.T) {
	json := GenerateFakeJSON()
	if json == "" {
		t.Error("generated JSON should not be empty")
	}

	validTypes := []string{"stock_ticker", "chat_message", "notification", "weather_update"}
	hasValidType := false
	for _, vt := range validTypes {
		if strings.Contains(json, vt) {
			hasValidType = true
			break
		}
	}

	if !hasValidType {
		t.Error("generated JSON should contain a valid message type")
	}
}

func TestGenerateStockMessage(t *testing.T) {
	msg := generateStockMessage(time.Now().Unix())

	if !strings.Contains(msg, "stock_ticker") {
		t.Error("stock message should contain stock_ticker type")
	}

	symbols := []string{"AAPL", "GOOGL", "MSFT", "AMZN", "TSLA", "META", "NVDA", "AMD"}
	hasSymbol := false
	for _, s := range symbols {
		if strings.Contains(msg, s) {
			hasSymbol = true
			break
		}
	}

	if !hasSymbol {
		t.Error("stock message should contain a valid stock symbol")
	}
}

func TestGenerateChatMessage(t *testing.T) {
	msg := generateChatMessage(time.Now().Unix())

	if !strings.Contains(msg, "chat_message") {
		t.Error("chat message should contain chat_message type")
	}
}

func TestGenerateNotificationMessage(t *testing.T) {
	msg := generateNotificationMessage(time.Now().Unix())

	if !strings.Contains(msg, "notification") {
		t.Error("notification message should contain notification type")
	}
}

func TestGenerateWeatherMessage(t *testing.T) {
	msg := generateWeatherMessage(time.Now().Unix())

	if !strings.Contains(msg, "weather_update") {
		t.Error("weather message should contain weather_update type")
	}
}

func TestGenerateIdleFrame(t *testing.T) {
	frame := GenerateIdleFrame()
	if frame == "" {
		t.Error("idle frame should not be empty")
	}
}

func TestGenerateFakeHTMLPage(t *testing.T) {
	html := GenerateFakeHTMLPage()

	if !strings.Contains(html, "nginx") {
		t.Error("fake HTML should contain nginx reference")
	}

	if !strings.Contains(html, "Welcome") {
		t.Error("fake HTML should contain Welcome text")
	}
}

func TestGenerateFakeNginx404(t *testing.T) {
	html := GenerateFakeNginx404()

	if !strings.Contains(html, "404") {
		t.Error("fake 404 page should contain 404")
	}
}

func TestFlowShaperRecordUpload(t *testing.T) {
	fs := NewFlowShaper()

	fs.RecordUpload(1024)

	if fs.uploadBytes != 1024 {
		t.Errorf("expected upload bytes 1024, got %d", fs.uploadBytes)
	}

	fs.RecordUpload(2048)

	if fs.uploadBytes != 3072 {
		t.Errorf("expected upload bytes 3072, got %d", fs.uploadBytes)
	}
}

func TestFlowShaperRecordDownload(t *testing.T) {
	fs := NewFlowShaper()

	fs.RecordDownload(1024)

	if fs.downloadBytes != 1024 {
		t.Errorf("expected download bytes 1024, got %d", fs.downloadBytes)
	}
}

func TestFlowShaperShouldSendAck(t *testing.T) {
	fs := NewFlowShaper()

	fs.lastUpdate = time.Now().Add(-100 * time.Millisecond)

	if !fs.ShouldSendAck() {
		t.Error("should send ack when elapsed time is in range")
	}

	fs.lastUpdate = time.Now()
	if fs.ShouldSendAck() {
		t.Error("should not send ack when elapsed time is too short")
	}

	fs.lastUpdate = time.Now().Add(-time.Second)
	if fs.ShouldSendAck() {
		t.Error("should not send ack when elapsed time is too long")
	}
}

func TestGenerateAckFrame(t *testing.T) {
	frame := GenerateAckFrame()
	if len(frame) == 0 {
		t.Error("ack frame should not be empty")
	}
}

func TestScrambleHTTPHeaders(t *testing.T) {
	headers := map[string]string{
		"Host": "example.com",
	}

	scrambled := ScrambleHTTPHeaders(headers)

	if scrambled["Host"] != "example.com" {
		t.Error("original headers should be preserved")
	}

	if scrambled["User-Agent"] == "" {
		t.Error("User-Agent should be set")
	}

	if scrambled["Origin"] == "" {
		t.Error("Origin should be set")
	}
}

func TestIsSuspiciousPath(t *testing.T) {
	tests := []struct {
		path       string
		suspicious bool
	}{
		{"/proxy/test", true},
		{"/tunnel/connect", true},
		{"/api/users", false},
		{"/static/style.css", false},
		{"/vpn/status", true},
	}

	for _, tt := range tests {
		result := IsSuspiciousPath(tt.path)
		if result != tt.suspicious {
			t.Errorf("IsSuspiciousPath(%q) = %v, want %v", tt.path, result, tt.suspicious)
		}
	}
}
