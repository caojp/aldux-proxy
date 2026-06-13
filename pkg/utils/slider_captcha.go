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
)

const (
	CaptchaWidth       = 320
	CaptchaHeight      = 160
	BlockSize          = 50
	BorderSize         = 2
	CaptchaExpireTime  = 5 * time.Minute
	MaxVerifyDeviation = 5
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
	CaptchaID  string `json:"captcha_id"`
	Background string `json:"background"`
	Slider     string `json:"slider"`
	SliderY    int    `json:"slider_y"`
}

func GenerateSliderCaptcha() (*CaptchaResponse, error) {
	bgImg := image.NewRGBA(image.Rect(0, 0, CaptchaWidth, CaptchaHeight))

	randColor := func() color.RGBA {
		r, _ := rand.Int(rand.Reader, big.NewInt(155))
		g, _ := rand.Int(rand.Reader, big.NewInt(155))
		b, _ := rand.Int(rand.Reader, big.NewInt(155))
		return color.RGBA{uint8(r.Int64() + 100), uint8(g.Int64() + 100), uint8(b.Int64() + 100), 255}
	}

	for y := 0; y < CaptchaHeight; y++ {
		for x := 0; x < CaptchaWidth; x++ {
			bgImg.Set(x, y, randColor())
		}
	}

	for i := 0; i < 30; i++ {
		x, _ := rand.Int(rand.Reader, big.NewInt(int64(CaptchaWidth)))
		y, _ := rand.Int(rand.Reader, big.NewInt(int64(CaptchaHeight)))
		r, _ := rand.Int(rand.Reader, big.NewInt(20))
		c := randColor()
		drawCircle(bgImg, int(x.Int64()), int(y.Int64()), int(r.Int64()), c)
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

	for y := 0; y < BlockSize; y++ {
		for x := 0; x < BlockSize; x++ {
			if mask.At(x, y) {
				bgImg.Set(int(sliderX.Int64())+x, int(sliderY.Int64())+y, color.RGBA{0, 0, 0, 180})
			}
		}
	}

	for y := 0; y < BlockSize; y++ {
		for x := 0; x < BlockSize; x++ {
			if isBorder(x, y, BlockSize, BorderSize) && mask.At(x, y) {
				bgImg.Set(int(sliderX.Int64())+x, int(sliderY.Int64())+y, color.White)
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
		CaptchaID:  captchaID,
		Background: bgBase64,
		Slider:     sliderBase64,
		SliderY:    int(sliderY.Int64()),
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
					img.Set(px, py, c)
				}
			}
		}
	}
}

func (cr *CaptchaResponse) ToJSON() string {
	data, _ := json.Marshal(cr)
	return string(data)
}
