package tunnel

import (
	crand "crypto/rand"
	"encoding/json"
	"math/big"
	mrand "math/rand"
	"sync"
	"time"
)

func init() {
	mrand.New(mrand.NewSource(time.Now().UnixNano()))
}

type AdvancedObfuscator struct {
	enabled          bool
	obfuscationLevel int
	protocolMimic    string
	mu               sync.Mutex
	lastActivity     time.Time
}

const (
	ObfuscationLevelLow    = 1
	ObfuscationLevelMedium = 2
	ObfuscationLevelHigh   = 3
)

var (
	protocolPatterns = map[string]*ProtocolPattern{
		"web": {
			Name:           "web",
			PacketSizeMean: 1500,
			PacketSizeStd:  500,
			IntervalMean:   100 * time.Millisecond,
			IntervalStd:    50 * time.Millisecond,
		},
		"video": {
			Name:           "video",
			PacketSizeMean: 10000,
			PacketSizeStd:  5000,
			IntervalMean:   20 * time.Millisecond,
			IntervalStd:    10 * time.Millisecond,
		},
		"chat": {
			Name:           "chat",
			PacketSizeMean: 500,
			PacketSizeStd:  200,
			IntervalMean:   1 * time.Second,
			IntervalStd:    500 * time.Millisecond,
		},
		"game": {
			Name:           "game",
			PacketSizeMean: 200,
			PacketSizeStd:  100,
			IntervalMean:   50 * time.Millisecond,
			IntervalStd:    25 * time.Millisecond,
		},
	}
)

type ProtocolPattern struct {
	Name           string
	PacketSizeMean int
	PacketSizeStd  int
	IntervalMean   time.Duration
	IntervalStd    time.Duration
}

func NewAdvancedObfuscator(level int, mimicProtocol string) *AdvancedObfuscator {
	if level < ObfuscationLevelLow {
		level = ObfuscationLevelLow
	}
	if level > ObfuscationLevelHigh {
		level = ObfuscationLevelHigh
	}

	if _, exists := protocolPatterns[mimicProtocol]; !exists {
		mimicProtocol = "web"
	}

	return &AdvancedObfuscator{
		enabled:          true,
		obfuscationLevel: level,
		protocolMimic:    mimicProtocol,
		lastActivity:     time.Now(),
	}
}

func (o *AdvancedObfuscator) ObfuscateData(data []byte) ([]byte, error) {
	if !o.enabled {
		return data, nil
	}

	result := data

	if o.obfuscationLevel >= ObfuscationLevelMedium {
		result = o.addAdaptivePadding(result)
	}

	if o.obfuscationLevel >= ObfuscationLevelHigh {
		result = o.mixWithFakeData(result)
	}

	return result, nil
}

func (o *AdvancedObfuscator) addAdaptivePadding(data []byte) []byte {
	o.mu.Lock()
	defer o.mu.Unlock()

	pattern := protocolPatterns[o.protocolMimic]
	targetSize := pattern.PacketSizeMean

	if len(data) >= targetSize {
		return data
	}

	paddingSize := targetSize - len(data)
	padding := make([]byte, paddingSize)
	if _, err := crand.Read(padding); err != nil {
		return data
	}

	result := make([]byte, len(data)+paddingSize)
	copy(result, data)
	copy(result[len(data):], padding)

	return result
}

func (o *AdvancedObfuscator) mixWithFakeData(data []byte) []byte {
	if len(data) == 0 {
		return data
	}

	fakeData := o.generateContextualFakeData()
	if fakeData == nil {
		return data
	}

	combined := make([]byte, 0, len(data)+len(fakeData))

	if o.shouldPrependFake() {
		combined = append(combined, fakeData...)
	}

	combined = append(combined, data...)

	if o.shouldAppendFake() {
		combined = append(combined, o.generateContextualFakeData()...)
	}

	return combined
}

func (o *AdvancedObfuscator) generateContextualFakeData() []byte {
	switch o.protocolMimic {
	case "web":
		return o.generateFakeHTTPData()
	case "video":
		return o.generateFakeVideoData()
	case "chat":
		return o.generateFakeChatData()
	case "game":
		return o.generateFakeGameData()
	default:
		return o.generateFakeHTTPData()
	}
}

func (o *AdvancedObfuscator) generateFakeHTTPData() []byte {
	httpMethods := []string{"GET", "POST", "PUT", "DELETE", "PATCH"}
	paths := []string{
		"/api/v1/users",
		"/static/js/app.js",
		"/images/logo.png",
		"/api/v1/feed",
		"/favicon.ico",
	}

	o.mu.Lock()
	methodIdx, _ := crand.Int(crand.Reader, big.NewInt(int64(len(httpMethods))))
	pathIdx, _ := crand.Int(crand.Reader, big.NewInt(int64(len(paths))))
	o.mu.Unlock()

	fakeRequest := map[string]interface{}{
		"method": httpMethods[methodIdx.Int64()],
		"path":   paths[pathIdx.Int64()],
		"headers": map[string]string{
			"Accept":          "application/json",
			"Content-Type":    "application/json",
			"X-Requested-With": "XMLHttpRequest",
		},
		"timestamp": time.Now().UnixNano(),
	}

	data, _ := json.Marshal(fakeRequest)
	return data
}

func (o *AdvancedObfuscator) generateFakeVideoData() []byte {
	codecs := []string{"h264", "vp9", "av1"}
	resolutions := []string{"1080p", "720p", "4K"}

	o.mu.Lock()
	codecIdx, _ := crand.Int(crand.Reader, big.NewInt(int64(len(codecs))))
	resIdx, _ := crand.Int(crand.Reader, big.NewInt(int64(len(resolutions))))
	o.mu.Unlock()

	fakeVideo := map[string]interface{}{
		"codec":       codecs[codecIdx.Int64()],
		"resolution":  resolutions[resIdx.Int64()],
		"timestamp":   time.Now().UnixNano(),
		"frame_index": time.Now().Unix() % 1000,
	}

	data, _ := json.Marshal(fakeVideo)
	return data
}

func (o *AdvancedObfuscator) generateFakeChatData() []byte {
	actions := []string{"typing", "message", "read", "delivered"}
	channels := []string{"general", "private", "group", "support"}

	o.mu.Lock()
	actionIdx, _ := crand.Int(crand.Reader, big.NewInt(int64(len(actions))))
	channelIdx, _ := crand.Int(crand.Reader, big.NewInt(int64(len(channels))))
	o.mu.Unlock()

	fakeChat := map[string]interface{}{
		"action":  actions[actionIdx.Int64()],
		"channel": channels[channelIdx.Int64()],
		"user_id": int64(1000 + time.Now().Unix()%1000),
		"timestamp": time.Now().Unix(),
	}

	data, _ := json.Marshal(fakeChat)
	return data
}

func (o *AdvancedObfuscator) generateFakeGameData() []byte {
	gameActions := []string{"move", "attack", "defend", "heal", "pickup", "drop"}
	directions := []string{"north", "south", "east", "west", "northeast", "southwest"}

	o.mu.Lock()
	actionIdx, _ := crand.Int(crand.Reader, big.NewInt(int64(len(gameActions))))
	dirIdx, _ := crand.Int(crand.Reader, big.NewInt(int64(len(directions))))
	o.mu.Unlock()

	fakeGame := map[string]interface{}{
		"action":   gameActions[actionIdx.Int64()],
		"direction": directions[dirIdx.Int64()],
		"player_id": int64(10000 + time.Now().Unix()%10000),
		"x":         int(time.Now().Unix() % 1000),
		"y":         int(time.Now().UnixNano() % 1000),
	}

	data, _ := json.Marshal(fakeGame)
	return data
}

func (o *AdvancedObfuscator) shouldPrependFake() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	prob := float64(o.obfuscationLevel) / 5.0
	randVal := mrand.Float64()
	return randVal < prob
}

func (o *AdvancedObfuscator) shouldAppendFake() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	prob := float64(o.obfuscationLevel) / 5.0
	randVal := mrand.Float64()
	return randVal < prob
}

func (o *AdvancedObfuscator) SetLevel(level int) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if level < ObfuscationLevelLow {
		level = ObfuscationLevelLow
	}
	if level > ObfuscationLevelHigh {
		level = ObfuscationLevelHigh
	}
	o.obfuscationLevel = level
}

func (o *AdvancedObfuscator) SetProtocolMimic(protocol string) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if _, exists := protocolPatterns[protocol]; exists {
		o.protocolMimic = protocol
	}
}

func (o *AdvancedObfuscator) Enable(enable bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.enabled = enable
}

func (o *AdvancedObfuscator) GetLevel() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.obfuscationLevel
}

func (o *AdvancedObfuscator) GetProtocolMimic() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.protocolMimic
}