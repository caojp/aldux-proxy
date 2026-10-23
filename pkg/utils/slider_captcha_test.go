package utils

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"
)

// seedCaptcha 直接注入一个已知滑块位置的验证码，避免依赖随机生成。
func seedCaptcha(id string, sliderX int) {
	captchaStore.add(&SliderCaptcha{
		ID:        id,
		SliderX:   sliderX,
		SliderY:   60,
		CreatedAt: time.Now(),
	})
}

func TestGenerateSliderCaptcha(t *testing.T) {
	resp, err := GenerateSliderCaptcha()
	if err != nil {
		t.Fatalf("GenerateSliderCaptcha 返回错误: %v", err)
	}

	if resp.CaptchaID == "" {
		t.Error("CaptchaID 不应为空")
	}
	for name, value := range map[string]string{"Background": resp.Background, "Slider": resp.Slider} {
		if !strings.HasPrefix(value, "data:image/png;base64,") {
			t.Errorf("%s 不是 PNG data URI: %.40q", name, value)
		}
		if len(value) < 100 {
			t.Errorf("%s 内容过短，疑似编码失败: %d 字节", name, len(value))
		}
	}
	if resp.SliderWidth != BlockSize || resp.SliderHeight != BlockSize {
		t.Errorf("拼图块尺寸 = %dx%d, want %dx%d",
			resp.SliderWidth, resp.SliderHeight, BlockSize, BlockSize)
	}

	// 滑块位置必须落在底图内，且留出 50 / 10 的边距
	if resp.SliderX < 50 || resp.SliderX >= CaptchaWidth-BlockSize {
		t.Errorf("SliderX = %d, 超出预期范围 [50, %d)", resp.SliderX, CaptchaWidth-BlockSize)
	}
	if resp.SliderY < 10 || resp.SliderY >= CaptchaHeight-BlockSize {
		t.Errorf("SliderY = %d, 超出预期范围 [10, %d)", resp.SliderY, CaptchaHeight-BlockSize)
	}

	if _, exists := captchaStore.get(resp.CaptchaID); !exists {
		t.Error("生成的验证码应已存入 captchaStore")
	}

	// 用返回的 SliderX 应能通过校验
	if ok, msg := VerifySliderCaptcha(&VerifyRequest{CaptchaID: resp.CaptchaID, SliderX: resp.SliderX}); !ok {
		t.Errorf("按生成位置校验应通过, got: %s", msg)
	}
}

func TestVerifySliderCaptcha_UnknownID(t *testing.T) {
	ok, msg := VerifySliderCaptcha(&VerifyRequest{CaptchaID: "no-such-captcha", SliderX: 100})

	if ok {
		t.Error("未知验证码不应通过")
	}
	if msg != "验证码不存在或已过期" {
		t.Errorf("提示 = %q", msg)
	}
}

// 位置错误必须允许重试：不能因为一次偏差就作废整个验证码。
func TestVerifySliderCaptcha_AllowsRetryOnWrongPosition(t *testing.T) {
	const id = "retry-captcha"
	seedCaptcha(id, 100)

	if ok, msg := VerifySliderCaptcha(&VerifyRequest{CaptchaID: id, SliderX: 100 + MaxVerifyDeviation + 1}); ok {
		t.Fatal("偏差超限不应通过")
	} else if msg != "验证失败，请重试" {
		t.Errorf("提示 = %q, want 验证失败，请重试", msg)
	}

	// 重试同一验证码，这次给出正确位置
	if ok, msg := VerifySliderCaptcha(&VerifyRequest{CaptchaID: id, SliderX: 100}); !ok {
		t.Errorf("重试应通过, got: %s", msg)
	}
}

// 偏差恰好等于阈值时应通过（边界包含）。
func TestVerifySliderCaptcha_DeviationBoundary(t *testing.T) {
	for _, deviation := range []int{-MaxVerifyDeviation, MaxVerifyDeviation} {
		id := "boundary-captcha"
		seedCaptcha(id, 100)

		if ok, msg := VerifySliderCaptcha(&VerifyRequest{CaptchaID: id, SliderX: 100 + deviation}); !ok {
			t.Errorf("偏差 %d 应通过, got: %s", deviation, msg)
		}
	}
}

func TestVerifySliderCaptcha_SuccessConsumesCaptcha(t *testing.T) {
	const id = "single-use-captcha"
	seedCaptcha(id, 200)

	ok, token := VerifySliderCaptcha(&VerifyRequest{CaptchaID: id, SliderX: 200})
	if !ok {
		t.Fatal("正确位置应通过")
	}
	if !ValidateCaptchaToken(token) {
		t.Errorf("返回的令牌应通过 ValidateCaptchaToken: %q", token)
	}
	// 令牌被消费后：验证码从存储移除，同一令牌不可二次通过
	if ValidateCaptchaToken(token) {
		t.Error("同一令牌不应二次通过（一次性消费）")
	}
	if _, exists := captchaStore.get(id); exists {
		t.Error("令牌消费后验证码应被移除")
	}

	if ok, _ := VerifySliderCaptcha(&VerifyRequest{CaptchaID: id, SliderX: 200}); ok {
		t.Error("已消费的验证码不应再次通过")
	}
}

// 伪造令牌（仅长度满足旧校验的随机串）必须被拒绝。
func TestValidateCaptchaToken_RejectsForgedToken(t *testing.T) {
	for _, forged := range []string{
		"fake-123456789012345",
		strings.Repeat("a", 32),
		"some-captcha-id.deadbeefdeadbeef",
	} {
		if ValidateCaptchaToken(forged) {
			t.Errorf("伪造令牌不应通过: %q", forged)
		}
	}
}

// 未通过滑块验证的验证码，即使拿到了带签名的令牌也必须被拒绝。
func TestValidateCaptchaToken_RejectsUnverified(t *testing.T) {
	const id = "unverified-captcha"
	seedCaptcha(id, 150)

	token := generateVerifyToken(id)
	if ValidateCaptchaToken(token) {
		t.Error("未通过滑块验证的验证码令牌不应通过")
	}
	if _, exists := captchaStore.get(id); !exists {
		t.Error("校验失败不应消费验证码")
	}
}

// 已被标记使用的验证码（尚未从存储移除）必须被拒绝。
func TestVerifySliderCaptcha_RejectsAlreadyVerified(t *testing.T) {
	const id = "used-captcha"
	seedCaptcha(id, 150)

	if !captchaStore.markVerified(id) {
		t.Fatal("首次标记应成功")
	}

	ok, msg := VerifySliderCaptcha(&VerifyRequest{CaptchaID: id, SliderX: 150})
	if ok {
		t.Fatal("已使用的验证码不应通过")
	}
	if msg != "验证码已被使用" {
		t.Errorf("提示 = %q, want 验证码已被使用", msg)
	}
}

// markVerified 必须只成功一次，保证并发下同一验证码不会被重复消费。
func TestCaptchaStore_MarkVerifiedOnlyOnce(t *testing.T) {
	const id = "mark-once"
	seedCaptcha(id, 100)

	if !captchaStore.markVerified(id) {
		t.Error("首次 markVerified 应返回 true")
	}
	if captchaStore.markVerified(id) {
		t.Error("重复 markVerified 应返回 false")
	}
	if captchaStore.markVerified("no-such-captcha") {
		t.Error("不存在的验证码应返回 false")
	}
}

func TestVerifySliderCaptcha_Expired(t *testing.T) {
	const id = "expired-captcha"
	captchaStore.add(&SliderCaptcha{
		ID:        id,
		SliderX:   100,
		CreatedAt: time.Now().Add(-2 * CaptchaExpireTime),
	})

	ok, msg := VerifySliderCaptcha(&VerifyRequest{CaptchaID: id, SliderX: 100})
	if ok {
		t.Fatal("过期验证码不应通过")
	}
	if msg != "验证码已过期" {
		t.Errorf("提示 = %q, want 验证码已过期", msg)
	}
	if _, exists := captchaStore.get(id); exists {
		t.Error("过期验证码应被移除")
	}
}

func TestCaptchaStore_CleanupExpired(t *testing.T) {
	captchaStore.add(&SliderCaptcha{ID: "cleanup-stale", CreatedAt: time.Now().Add(-2 * CaptchaExpireTime)})
	captchaStore.add(&SliderCaptcha{ID: "cleanup-fresh", CreatedAt: time.Now()})

	captchaStore.cleanupExpired()

	if _, exists := captchaStore.get("cleanup-stale"); exists {
		t.Error("过期验证码应被清理")
	}
	if _, exists := captchaStore.get("cleanup-fresh"); !exists {
		t.Error("未过期验证码不应被清理")
	}
}

func TestValidateCaptchaToken(t *testing.T) {
	// 新语义：令牌必须由本进程签发（HMAC 验签）且对应验证码已通过滑块验证。
	// 畸形、伪造或仅长度达标的令牌一律拒绝。
	for _, token := range []string{
		"",
		"short",
		"01234567890",
		"no-dot-here",
		"id.zzzzzzzzzzzzzzzzzzzzzzzzzzzzzz",
	} {
		if ValidateCaptchaToken(token) {
			t.Errorf("畸形/伪造令牌不应通过: %q", token)
		}
	}
}

func TestRandInt(t *testing.T) {
	for _, n := range []int{1, 10, 360} {
		for i := 0; i < 200; i++ {
			if got := randInt(n); got < 0 || got >= n {
				t.Fatalf("randInt(%d) = %d, 越界", n, got)
			}
		}
	}

	for _, n := range []int{0, -1, -100} {
		if got := randInt(n); got != 0 {
			t.Errorf("randInt(%d) = %d, want 0", n, got)
		}
	}
}

func TestBlendPixel_OutOfBoundsIsIgnored(t *testing.T) {
	img := newGradientBackground()
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}

	// 越界坐标必须被静默忽略，不能 panic
	blendPixel(img, -1, -1, white)
	blendPixel(img, CaptchaWidth, CaptchaHeight, white)
	blendPixel(img, CaptchaWidth+10, 0, white)

	// 不透明色叠加后该像素应变为该色
	blendPixel(img, 0, 0, white)
	if got := img.At(0, 0).(color.RGBA); got != white {
		t.Errorf("(0,0) = %v, want %v", got, white)
	}
}

// 半透明色叠加应落在原色与目标色之间。
func TestBlendPixel_AlphaBlends(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, CaptchaWidth, CaptchaHeight))
	img.Set(0, 0, color.RGBA{R: 0, G: 0, B: 0, A: 255})

	blendPixel(img, 0, 0, color.RGBA{R: 255, G: 255, B: 255, A: 128})

	got := img.At(0, 0).(color.RGBA)
	if got.R == 0 || got.R == 255 {
		t.Errorf("半透明叠加结果应介于 0 与 255 之间, got R = %d", got.R)
	}
	if got.A != 255 {
		t.Errorf("混合后 alpha 应固定为 255, got %d", got.A)
	}
}

func TestCreatePuzzleMask(t *testing.T) {
	const size = BlockSize
	mask := createPuzzleMask(size)

	// 四角在圆形掩码之外
	for _, p := range [][2]int{{0, 0}, {size - 1, 0}, {0, size - 1}, {size - 1, size - 1}} {
		if mask.At(p[0], p[1]) {
			t.Errorf("角点 %v 不应在掩码内", p)
		}
	}

	// 圆心必须在掩码内
	if !mask.At(size/2, size/2) {
		t.Error("圆心应在掩码内")
	}

	// 越界访问返回 false
	if mask.At(-1, 0) || mask.At(0, -1) || mask.At(size, size) {
		t.Error("越界访问应返回 false")
	}
}

func TestExtractPuzzlePiece(t *testing.T) {
	bg := newGradientBackground()
	const x, y = 80, 40

	piece := extractPuzzlePiece(bg, x, y)

	if piece.Bounds().Dx() != BlockSize || piece.Bounds().Dy() != BlockSize {
		t.Errorf("拼图块尺寸 = %v, want %dx%d", piece.Bounds(), BlockSize, BlockSize)
	}

	// 掩码之外的像素应被置为透明
	if _, _, _, a := piece.At(0, 0).RGBA(); a != 0 {
		t.Errorf("拼图块左上角应透明, alpha = %d", a)
	}

	// 底图上圆心位置应留下缺口（深灰阴影或白色边框）
	_, _, _, a := bg.At(x+BlockSize/2, y+BlockSize/2).RGBA()
	if a == 0 {
		t.Error("底图缺口位置不应透明")
	}
}

func TestRandomSliderPosition_WithinMargins(t *testing.T) {
	for i := 0; i < 200; i++ {
		x, y := randomSliderPosition()

		if x < 50 || x > CaptchaWidth-BlockSize-50+50 {
			t.Fatalf("x = %d 越界", x)
		}
		if y < 10 || y > CaptchaHeight-BlockSize-20+10 {
			t.Fatalf("y = %d 越界", y)
		}
	}
}
