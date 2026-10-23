package utils

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/big"
	"strings"
	"sync"
	"time"
)

const (
	CaptchaWidth       = 320
	CaptchaHeight      = 160
	BlockSize          = 50
	BorderSize         = 2
	CaptchaExpireTime  = 5 * time.Minute
	MaxVerifyDeviation = 10 // 验证偏差：滑块按钮宽度(40)和拼图块宽度(50)差异为5px

	// 装饰形状与噪点的数量
	decorationCount = 40
	noiseCount      = 300
)

type SliderCaptcha struct {
	ID        string
	SliderX   int
	SliderY   int
	CreatedAt time.Time
	Verified  bool
}

type CaptchaStore struct {
	captchas map[string]*SliderCaptcha
	mu       sync.RWMutex
}

var captchaStore = &CaptchaStore{
	captchas: make(map[string]*SliderCaptcha),
}

// captchaHMACKey 是签发滑块验证令牌的进程内随机密钥。
// 令牌由本进程签发并校验，单实例部署下重启即失效——符合验证码「短时效、一次性」语义。
var captchaHMACKey = func() []byte {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return key
}()

func init() {
	go captchaStore.startCleanup()
}

func (s *CaptchaStore) startCleanup() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		s.cleanupExpired()
	}
}

func (s *CaptchaStore) cleanupExpired() {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for id, captcha := range s.captchas {
		if now.Sub(captcha.CreatedAt) > CaptchaExpireTime {
			delete(s.captchas, id)
		}
	}
}

func (s *CaptchaStore) add(captcha *SliderCaptcha) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.captchas[captcha.ID] = captcha
}

func (s *CaptchaStore) get(id string) (*SliderCaptcha, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	captcha, exists := s.captchas[id]
	return captcha, exists
}

func (s *CaptchaStore) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.captchas, id)
}

// markVerified 在锁内把验证码标记为已使用；已被使用或不存在时返回 false。
//
// 直接在 get 返回的指针上写 Verified 会与并发验证构成数据竞争，
// 且两个并发请求可能同时通过「是否已使用」的检查。
func (s *CaptchaStore) markVerified(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	captcha, exists := s.captchas[id]
	if !exists || captcha.Verified {
		return false
	}
	captcha.Verified = true
	return true
}

type CaptchaResponse struct {
	CaptchaID    string `json:"captcha_id"`
	Background   string `json:"background"`
	Slider       string `json:"slider"`
	SliderX      int    `json:"slider_x"`
	SliderY      int    `json:"slider_y"`
	SliderWidth  int    `json:"slider_width"`
	SliderHeight int    `json:"slider_height"`
}

// randInt 返回 [0, n) 内的密码学安全随机数；n <= 0 时返回 0。
//
// 此前每处都写 `rand.Int(rand.Reader, big.NewInt(int64(n)))` 再忽略错误、
// 调用 .Int64() 转换，全文件重复了近二十遍。
func randInt(n int) int {
	if n <= 0 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

// generateVibrantColor 生成鲜艳的颜色
func generateVibrantColor() color.RGBA {
	// 随机色调，高饱和度 (70-100%)，适中亮度 (50-80%)
	h := float64(randInt(360))
	s := float64(randInt(30)+70) / 100.0
	l := float64(randInt(30)+50) / 100.0

	return hslToRgb(h, s, l)
}

// blendColors 按 ratio 把 c2 混合到 c1 上
func blendColors(c1, c2 color.RGBA, ratio float64) color.RGBA {
	return color.RGBA{
		R: uint8(float64(c1.R)*(1-ratio) + float64(c2.R)*ratio),
		G: uint8(float64(c1.G)*(1-ratio) + float64(c2.G)*ratio),
		B: uint8(float64(c1.B)*(1-ratio) + float64(c2.B)*ratio),
		A: 255,
	}
}

// generateTransparentColor 生成半透明装饰色
func generateTransparentColor() color.RGBA {
	return color.RGBA{
		R: uint8(randInt(256)),
		G: uint8(randInt(256)),
		B: uint8(randInt(256)),
		A: uint8(randInt(80) + 30),
	}
}

// hslToRgb HSL转RGB
func hslToRgb(h, s, l float64) color.RGBA {
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2

	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}

	return color.RGBA{
		R: uint8((r + m) * 255),
		G: uint8((g + m) * 255),
		B: uint8((b + m) * 255),
		A: 255,
	}
}

// blendPixel 把颜色 c 按自身 alpha 叠加到 (x,y)；越界时忽略。
//
// drawCircle / drawRectangle / drawTriangle / drawLine 与噪点绘制此前各自
// 抄了一遍同样的「取原色 → 算 alpha → 混合 → Set」四行。
func blendPixel(img *image.RGBA, x, y int, c color.RGBA) {
	if x < 0 || x >= CaptchaWidth || y < 0 || y >= CaptchaHeight {
		return
	}
	orig := img.At(x, y).(color.RGBA)
	img.Set(x, y, blendColors(orig, c, float64(c.A)/255.0))
}

// drawRectangle 绘制矩形
func drawRectangle(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			blendPixel(img, x+dx, y+dy, c)
		}
	}
}

// drawTriangle 绘制三角形
func drawTriangle(img *image.RGBA, x, y, size int, c color.RGBA) {
	for dy := 0; dy < size; dy++ {
		width := dy * 2
		startX := x - width/2
		for dx := 0; dx < width; dx++ {
			blendPixel(img, startX+dx, y+dy, c)
		}
	}
}

// drawLine 绘制线条
func drawLine(img *image.RGBA, x, y, length int, c color.RGBA) {
	radians := float64(randInt(360)) * math.Pi / 180.0

	for i := 0; i < length; i++ {
		px := int(float64(x) + float64(i)*math.Cos(radians))
		py := int(float64(y) + float64(i)*math.Sin(radians))
		blendPixel(img, px, py, c)
	}
}

// drawCircle 绘制实心圆
func drawCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r {
				blendPixel(img, cx+x, cy+y, c)
			}
		}
	}
}

// newGradientBackground 生成两色对角线渐变底图
func newGradientBackground() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, CaptchaWidth, CaptchaHeight))
	from := generateVibrantColor()
	to := generateVibrantColor()

	total := float64(CaptchaWidth + CaptchaHeight)
	for y := 0; y < CaptchaHeight; y++ {
		for x := 0; x < CaptchaWidth; x++ {
			img.Set(x, y, blendColors(from, to, float64(x+y)/total))
		}
	}

	return img
}

// drawDecorations 随机叠加装饰形状，提升自动识别难度
func drawDecorations(img *image.RGBA, count int) {
	for i := 0; i < count; i++ {
		x, y := randInt(CaptchaWidth), randInt(CaptchaHeight)
		size := randInt(25)
		c := generateTransparentColor()

		switch randInt(4) {
		case 0:
			drawCircle(img, x, y, size+5, c)
		case 1:
			drawRectangle(img, x, y, size+10, size+10, c)
		case 2:
			drawTriangle(img, x, y, size+8, c)
		case 3:
			drawLine(img, x, y, size+20, c)
		}
	}
}

// drawNoise 叠加灰度噪点
func drawNoise(img *image.RGBA, count int) {
	for i := 0; i < count; i++ {
		gray := uint8(randInt(60) + 100)
		c := color.RGBA{gray, gray, gray, uint8(randInt(40) + 20)}

		blendPixel(img, randInt(CaptchaWidth), randInt(CaptchaHeight), c)
	}
}

// randomSliderPosition 随机挑选拼图块位置，留出边距避免贴边
func randomSliderPosition() (x, y int) {
	x = randInt(CaptchaWidth-BlockSize-50) + 50
	y = randInt(CaptchaHeight-BlockSize-20) + 10
	return x, y
}

// extractPuzzlePiece 从底图抠出拼图块，同时在底图上留下缺口阴影与高亮边框。
func extractPuzzlePiece(bgImg *image.RGBA, sliderX, sliderY int) *image.RGBA {
	blockImg := image.NewRGBA(image.Rect(0, 0, BlockSize, BlockSize))
	draw.Draw(blockImg, blockImg.Bounds(), bgImg, image.Point{X: sliderX, Y: sliderY}, draw.Src)

	mask := createPuzzleMask(BlockSize)

	for y := 0; y < BlockSize; y++ {
		for x := 0; x < BlockSize; x++ {
			if !mask.At(x, y) {
				// 掩码之外不参与拼图
				blockImg.Set(x, y, color.Transparent)
				continue
			}

			// 缺口：边框高亮，其余铺阴影（后者先画，前者覆盖）
			px, py := sliderX+x, sliderY+y
			if isBorder(x, y, BlockSize, BorderSize) {
				bgImg.Set(px, py, color.RGBA{255, 255, 255, 255})
				continue
			}
			bgImg.Set(px, py, color.RGBA{40, 40, 40, 200})
		}
	}

	return blockImg
}

func GenerateSliderCaptcha() (*CaptchaResponse, error) {
	bgImg := newGradientBackground()
	drawDecorations(bgImg, decorationCount)
	drawNoise(bgImg, noiseCount)

	sliderX, sliderY := randomSliderPosition()
	blockImg := extractPuzzlePiece(bgImg, sliderX, sliderY)

	bgBase64, err := imageToBase64(bgImg)
	if err != nil {
		return nil, err
	}

	sliderBase64, err := imageToBase64(blockImg)
	if err != nil {
		return nil, err
	}

	captchaID := generateCaptchaID()
	captchaStore.add(&SliderCaptcha{
		ID:        captchaID,
		SliderX:   sliderX,
		SliderY:   sliderY,
		CreatedAt: time.Now(),
	})

	return &CaptchaResponse{
		CaptchaID:    captchaID,
		Background:   bgBase64,
		Slider:       sliderBase64,
		SliderX:      sliderX,
		SliderY:      sliderY,
		SliderWidth:  BlockSize,
		SliderHeight: BlockSize,
	}, nil
}

type VerifyRequest struct {
	CaptchaID string `json:"captcha_id"`
	SliderX   int    `json:"slider_x"`
}

// VerifySliderCaptcha 校验滑块位置。
//
// 偏差超限时保留验证码供重试；验证通过则标记为已使用（保留在存储中，
// 供 ValidateCaptchaToken 校验时查询状态并一次性消费），避免同一验证码被复用。
func VerifySliderCaptcha(req *VerifyRequest) (bool, string) {
	captcha, exists := captchaStore.get(req.CaptchaID)
	if !exists {
		return false, "验证码不存在或已过期"
	}

	if time.Since(captcha.CreatedAt) > CaptchaExpireTime {
		captchaStore.remove(req.CaptchaID)
		return false, "验证码已过期"
	}

	if math.Abs(float64(req.SliderX-captcha.SliderX)) > MaxVerifyDeviation {
		return false, "验证失败，请重试"
	}

	if !captchaStore.markVerified(req.CaptchaID) {
		return false, "验证码已被使用"
	}

	return true, generateVerifyToken(req.CaptchaID)
}

// ValidateCaptchaToken 校验滑块验证令牌。
//
// 令牌必须满足：由本进程签发（HMAC 验签）、对应验证码已通过滑块验证且未过期。
// 校验通过即一次性消费（移除验证码），同一令牌不可复用；未通过滑块的验证码
// 或任意伪造串一律拒绝。
func ValidateCaptchaToken(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return false
	}
	captchaID, sigHex := parts[0], parts[1]

	mac := hmac.New(sha256.New, captchaHMACKey)
	_, _ = mac.Write([]byte(captchaID))
	sig, err := hex.DecodeString(sigHex)
	if err != nil || !hmac.Equal(mac.Sum(nil), sig) {
		return false
	}

	captcha, exists := captchaStore.get(captchaID)
	if !exists || !captcha.Verified || time.Since(captcha.CreatedAt) > CaptchaExpireTime {
		return false
	}

	// 一次性消费：校验成功即移除，同一令牌不可二次使用
	captchaStore.remove(captchaID)
	return true
}

// randomToken 返回 n 字节随机数据的 URL-safe base64 编码，尾部可附加附加信息。
func randomToken(n int, suffix string) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.URLEncoding.EncodeToString(append(b, suffix...))
}

func generateCaptchaID() string {
	return randomToken(16, "")
}

// generateVerifyToken 为已通过滑块验证的验证码签发一次性令牌：`<captchaID>.<HMAC(captchaID)>`。
// 令牌携带可解析的 captchaID，校验时验签并查证验证码状态，防止伪造与复用。
func generateVerifyToken(captchaID string) string {
	mac := hmac.New(sha256.New, captchaHMACKey)
	_, _ = mac.Write([]byte(captchaID))
	return captchaID + "." + hex.EncodeToString(mac.Sum(nil))
}

func imageToBase64(img *image.RGBA) (string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func createPuzzleMask(size int) *PuzzleMask {
	mask := &PuzzleMask{
		size: size,
		data: make([][]bool, size),
	}

	for i := range mask.data {
		mask.data[i] = make([]bool, size)
	}

	center := size / 2
	radius := size/2 - 5

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := x - center
			dy := y - center
			dist := math.Sqrt(float64(dx*dx + dy*dy))
			if dist <= float64(radius) {
				mask.data[y][x] = true
			}
		}
	}

	notchSize := size / 5
	notchY := center - notchSize

	for y := notchY - notchSize; y <= notchY; y++ {
		for x := center - notchSize/2; x <= center+notchSize/2; x++ {
			if y >= 0 && y < size && x >= 0 && x < size {
				mask.data[y][x] = true
			}
		}
	}

	return mask
}

type PuzzleMask struct {
	size int
	data [][]bool
}

func (m *PuzzleMask) At(x, y int) bool {
	if x < 0 || x >= m.size || y < 0 || y >= m.size {
		return false
	}
	return m.data[y][x]
}

func isBorder(x, y, size, border int) bool {
	return x < border || x >= size-border || y < border || y >= size-border
}
