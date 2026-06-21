package utils

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/big"
	"sync"
	"time"

	_ "image/jpeg"
	_ "image/png"
)

const (
	CaptchaWidth       = 320
	CaptchaHeight      = 160
	BlockSize          = 50
	BorderSize         = 2
	CaptchaExpireTime  = 5 * time.Minute
	MaxVerifyDeviation = 10 // 验证偏差：滑块按钮宽度(40)和拼图块宽度(50)差异为5px
)

type SliderCaptcha struct {
	ID         string
	SliderX    int
	SliderY    int
	CreatedAt  time.Time
	Verified   bool
	SecretHash string
}

type CaptchaStore struct {
	captchas map[string]*SliderCaptcha
	mu       sync.RWMutex
}

var captchaStore = &CaptchaStore{
	captchas: make(map[string]*SliderCaptcha),
}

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

type CaptchaResponse struct {
	CaptchaID     string `json:"captcha_id"`
	Background    string `json:"background"`
	Slider        string `json:"slider"`
	SliderX       int    `json:"slider_x"`
	SliderY       int    `json:"slider_y"`
	SliderWidth   int    `json:"slider_width"`
	SliderHeight  int    `json:"slider_height"`
}

// generateVibrantColor 生成鲜艳的颜色
func generateVibrantColor() color.RGBA {
	// 选择一个随机色调，然后生成高饱和度和适中亮度的颜色
	hue, _ := rand.Int(rand.Reader, big.NewInt(360))
	h := float64(hue.Int64())

	// 高饱和度 (70-100%)
	satVal, _ := rand.Int(rand.Reader, big.NewInt(30))
	s := float64(satVal.Int64() + 70) / 100.0

	// 适中亮度 (50-80%)
	lightVal, _ := rand.Int(rand.Reader, big.NewInt(30))
	l := float64(lightVal.Int64() + 50) / 100.0

	return hslToRgb(h, s, l)
}

// blendColors 混合两个颜色
func blendColors(c1, c2 color.RGBA, ratio float64) color.RGBA {
	return color.RGBA{
		R: uint8(float64(c1.R) * (1 - ratio) + float64(c2.R) * ratio),
		G: uint8(float64(c1.G) * (1 - ratio) + float64(c2.G) * ratio),
		B: uint8(float64(c1.B) * (1 - ratio) + float64(c2.B) * ratio),
		A: 255,
	}
}

// generateTransparentColor 生成半透明装饰色
func generateTransparentColor() color.RGBA {
	r, _ := rand.Int(rand.Reader, big.NewInt(256))
	g, _ := rand.Int(rand.Reader, big.NewInt(256))
	b, _ := rand.Int(rand.Reader, big.NewInt(256))
	alpha, _ := rand.Int(rand.Reader, big.NewInt(80))
	return color.RGBA{uint8(r.Int64()), uint8(g.Int64()), uint8(b.Int64()), uint8(alpha.Int64() + 30)}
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

// drawRectangle 绘制矩形
func drawRectangle(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			px := x + dx
			py := y + dy
			if px >= 0 && px < CaptchaWidth && py >= 0 && py < CaptchaHeight {
				// 混合颜色实现半透明效果
				orig := img.At(px, py).(color.RGBA)
				alphaRatio := float64(c.A) / 255.0
				newColor := color.RGBA{
					R: uint8(float64(orig.R)*(1-alphaRatio) + float64(c.R)*alphaRatio),
					G: uint8(float64(orig.G)*(1-alphaRatio) + float64(c.G)*alphaRatio),
					B: uint8(float64(orig.B)*(1-alphaRatio) + float64(c.B)*alphaRatio),
					A: 255,
				}
				img.Set(px, py, newColor)
			}
		}
	}
}

// drawTriangle 绘制三角形
func drawTriangle(img *image.RGBA, x, y, size int, c color.RGBA) {
	for dy := 0; dy < size; dy++ {
		width := dy * 2
		startX := x - width/2
		for dx := 0; dx < width; dx++ {
			px := startX + dx
			py := y + dy
			if px >= 0 && px < CaptchaWidth && py >= 0 && py < CaptchaHeight {
				orig := img.At(px, py).(color.RGBA)
				alphaRatio := float64(c.A) / 255.0
				newColor := color.RGBA{
					R: uint8(float64(orig.R)*(1-alphaRatio) + float64(c.R)*alphaRatio),
					G: uint8(float64(orig.G)*(1-alphaRatio) + float64(c.G)*alphaRatio),
					B: uint8(float64(orig.B)*(1-alphaRatio) + float64(c.B)*alphaRatio),
					A: 255,
				}
				img.Set(px, py, newColor)
			}
		}
	}
}

// drawLine 绘制线条
func drawLine(img *image.RGBA, x, y, length int, c color.RGBA) {
	angle, _ := rand.Int(rand.Reader, big.NewInt(360))
	radians := float64(angle.Int64()) * math.Pi / 180.0

	for i := 0; i < length; i++ {
		px := int(float64(x) + float64(i)*math.Cos(radians))
		py := int(float64(y) + float64(i)*math.Sin(radians))
		if px >= 0 && px < CaptchaWidth && py >= 0 && py < CaptchaHeight {
			orig := img.At(px, py).(color.RGBA)
			alphaRatio := float64(c.A) / 255.0
			newColor := color.RGBA{
				R: uint8(float64(orig.R)*(1-alphaRatio) + float64(c.R)*alphaRatio),
				G: uint8(float64(orig.G)*(1-alphaRatio) + float64(c.G)*alphaRatio),
				B: uint8(float64(orig.B)*(1-alphaRatio) + float64(c.B)*alphaRatio),
				A: 255,
			}
			img.Set(px, py, newColor)
		}
	}
}

func GenerateSliderCaptcha() (*CaptchaResponse, error) {
	bgImg := image.NewRGBA(image.Rect(0, 0, CaptchaWidth, CaptchaHeight))

	// 生成渐变背景 - 使用两种随机鲜艳颜色创建对角线渐变
	color1 := generateVibrantColor()
	color2 := generateVibrantColor()

	for y := 0; y < CaptchaHeight; y++ {
		for x := 0; x < CaptchaWidth; x++ {
			// 对角线渐变
			ratio := float64(x+y) / float64(CaptchaWidth+CaptchaHeight)
			c := blendColors(color1, color2, ratio)
			bgImg.Set(x, y, c)
		}
	}

	// 添加装饰性图案 - 多样化形状
	for i := 0; i < 40; i++ {
		x, _ := rand.Int(rand.Reader, big.NewInt(int64(CaptchaWidth)))
		y, _ := rand.Int(rand.Reader, big.NewInt(int64(CaptchaHeight)))
		size, _ := rand.Int(rand.Reader, big.NewInt(25))
		shapeType, _ := rand.Int(rand.Reader, big.NewInt(4))

		c := generateTransparentColor()
		switch shapeType.Int64() {
		case 0:
			drawCircle(bgImg, int(x.Int64()), int(y.Int64()), int(size.Int64())+5, c)
		case 1:
			drawRectangle(bgImg, int(x.Int64()), int(y.Int64()), int(size.Int64())+10, int(size.Int64())+10, c)
		case 2:
			drawTriangle(bgImg, int(x.Int64()), int(y.Int64()), int(size.Int64())+8, c)
		case 3:
			drawLine(bgImg, int(x.Int64()), int(y.Int64()), int(size.Int64())+20, c)
		}
	}

	// 添加噪点纹理增强真实感
	for i := 0; i < 300; i++ {
		x, _ := rand.Int(rand.Reader, big.NewInt(int64(CaptchaWidth)))
		y, _ := rand.Int(rand.Reader, big.NewInt(int64(CaptchaHeight)))
		grayVal, _ := rand.Int(rand.Reader, big.NewInt(60))
		gray := uint8(grayVal.Int64() + 100)
		alpha, _ := rand.Int(rand.Reader, big.NewInt(40))
		c := color.RGBA{gray, gray, gray, uint8(alpha.Int64() + 20)}
		orig := bgImg.At(int(x.Int64()), int(y.Int64())).(color.RGBA)
		alphaRatio := float64(c.A) / 255.0
		newColor := color.RGBA{
			R: uint8(float64(orig.R)*(1-alphaRatio) + float64(c.R)*alphaRatio),
			G: uint8(float64(orig.G)*(1-alphaRatio) + float64(c.G)*alphaRatio),
			B: uint8(float64(orig.B)*(1-alphaRatio) + float64(c.B)*alphaRatio),
			A: 255,
		}
		bgImg.Set(int(x.Int64()), int(y.Int64()), newColor)
	}

	sliderX, _ := rand.Int(rand.Reader, big.NewInt(int64(CaptchaWidth-BlockSize-50)))
	sliderY, _ := rand.Int(rand.Reader, big.NewInt(int64(CaptchaHeight-BlockSize-20)))
	sliderX = big.NewInt(sliderX.Int64() + 50)
	sliderY = big.NewInt(sliderY.Int64() + 10)

	blockImg := image.NewRGBA(image.Rect(0, 0, BlockSize, BlockSize))
	draw.Draw(blockImg, blockImg.Bounds(), bgImg, image.Point{int(sliderX.Int64()), int(sliderY.Int64())}, draw.Src)

	mask := createPuzzleMask(BlockSize)
	for y := 0; y < BlockSize; y++ {
		for x := 0; x < BlockSize; x++ {
			if !mask.At(x, y) {
				blockImg.Set(x, y, color.Transparent)
			}
		}
	}

	// 在背景图上绘制拼图块缺口阴影
	for y := 0; y < BlockSize; y++ {
		for x := 0; x < BlockSize; x++ {
			if mask.At(x, y) {
				bgImg.Set(int(sliderX.Int64())+x, int(sliderY.Int64())+y, color.RGBA{40, 40, 40, 200})
			}
		}
	}

	// 绘制拼图块缺口边框
	for y := 0; y < BlockSize; y++ {
		for x := 0; x < BlockSize; x++ {
			if isBorder(x, y, BlockSize, BorderSize) && mask.At(x, y) {
				bgImg.Set(int(sliderX.Int64())+x, int(sliderY.Int64())+y, color.RGBA{255, 255, 255, 255})
			}
		}
	}

	bgBase64, err := imageToBase64(bgImg)
	if err != nil {
		return nil, err
	}

	sliderBase64, err := imageToBase64(blockImg)
	if err != nil {
		return nil, err
	}

	captchaID := generateCaptchaID()

	captcha := &SliderCaptcha{
		ID:        captchaID,
		SliderX:   int(sliderX.Int64()),
		SliderY:   int(sliderY.Int64()),
		CreatedAt: time.Now(),
		Verified:  false,
	}

	captchaStore.add(captcha)

	return &CaptchaResponse{
		CaptchaID:     captchaID,
		Background:   bgBase64,
		Slider:       sliderBase64,
		SliderX:      int(sliderX.Int64()),
		SliderY:      int(sliderY.Int64()),
		SliderWidth:  BlockSize,
		SliderHeight: BlockSize,
	}, nil
}

type VerifyRequest struct {
	CaptchaID string `json:"captcha_id"`
	SliderX   int    `json:"slider_x"`
}

func VerifySliderCaptcha(req *VerifyRequest) (bool, string) {
	captcha, exists := captchaStore.get(req.CaptchaID)
	if !exists {
		return false, "验证码不存在或已过期"
	}

	if captcha.Verified {
		return false, "验证码已被使用"
	}

	if time.Since(captcha.CreatedAt) > CaptchaExpireTime {
		captchaStore.remove(req.CaptchaID)
		return false, "验证码已过期"
	}

	deviation := int(math.Abs(float64(req.SliderX - captcha.SliderX)))
	if deviation > MaxVerifyDeviation {
		return false, "验证失败，请重试"
	}

	captcha.Verified = true

	token := generateVerifyToken(req.CaptchaID)

	// 验证成功后立即移除验证码，避免重复使用
	captchaStore.remove(req.CaptchaID)

	return true, token
}

func ValidateCaptchaToken(token string) bool {
	return token != "" && len(token) > 10
}

func generateCaptchaID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

func generateVerifyToken(captchaID string) string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(append(b, []byte(captchaID)...))
}

func imageToBase64(img *image.RGBA) (string, error) {
	buf := make([]byte, 0, 1024*1024)
	writer := &bytesWriter{buf: &buf}
	if err := png.Encode(writer, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf), nil
}

type bytesWriter struct {
	buf *[]byte
}

func (w *bytesWriter) Write(p []byte) (n int, err error) {
	*w.buf = append(*w.buf, p...)
	return len(p), nil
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
		for x := center - notchSize/2; x <= center + notchSize/2; x++ {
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

func drawCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x + y*y <= r*r {
				px := cx + x
				py := cy + y
				if px >= 0 && px < CaptchaWidth && py >= 0 && py < CaptchaHeight {
					orig := img.At(px, py).(color.RGBA)
					alphaRatio := float64(c.A) / 255.0
					newColor := color.RGBA{
						R: uint8(float64(orig.R)*(1-alphaRatio) + float64(c.R)*alphaRatio),
						G: uint8(float64(orig.G)*(1-alphaRatio) + float64(c.G)*alphaRatio),
						B: uint8(float64(orig.B)*(1-alphaRatio) + float64(c.B)*alphaRatio),
						A: 255,
					}
					img.Set(px, py, newColor)
				}
			}
		}
	}
}

func (cr *CaptchaResponse) ToJSON() string {
	data, _ := json.Marshal(cr)
	return string(data)
}