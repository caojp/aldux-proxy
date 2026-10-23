package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"aldux-proxy/manager/internal/service"
	"aldux-proxy/pkg/utils"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const testJWTSecret = "test-jwt-secret-key-for-testing-only-32chars"

// setupTestHandler 创建测试用的 APIHandler 及其依赖
func setupTestHandler() (*APIHandler, *gorm.DB, func()) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic(err)
	}

	// SQLite 内存数据库在多连接下不共享状态，限制为单连接
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)

	err = db.AutoMigrate(
		&model.User{},
		&model.Node{},
		&model.UserConnection{},
		&model.TrafficLog{},
		&model.ErrorLog{},
		&model.SystemConfig{},
		&model.LoginLog{},
		&model.AuditLog{},
		&model.UserSession{},
		&model.UserPreference{},
	)
	if err != nil {
		panic(err)
	}

	userRepo := repository.NewUserRepository(db)
	nodeRepo := repository.NewNodeRepository(db)
	connRepo := repository.NewConnectionRepository(db)
	trafficRepo := repository.NewTrafficLogRepository(db)
	errorLogRepo := repository.NewErrorLogRepository(db)
	loginLogRepo := repository.NewLoginLogRepository(db)
	configRepo := repository.NewSystemConfigRepository(db)
	sessionRepo := repository.NewSessionRepository(db)
	userPrefRepo := repository.NewUserPreferenceRepository(db)

	auditService := service.NewAuditService(db)
	authService, err := service.NewAuthService(testJWTSecret, 24, auditService, userRepo)
	if err != nil {
		panic(err)
	}
	userService := service.NewUserService(userRepo, connRepo, nodeRepo)
	nodeService := service.NewNodeService(nodeRepo, connRepo, trafficRepo, errorLogRepo, userRepo)
	metricsService := service.NewMetricsService()
	securityService := service.NewSecurityService(configRepo)
	sessionService := service.NewSessionService(sessionRepo)
	totpService := service.NewTOTPService(userRepo, "test")

	rateLimiter := utils.NewAPIRateLimiter(utils.DefaultRateLimitConfig())

	handler := NewAPIHandler(HandlerDeps{
		UserService:        userService,
		NodeService:        nodeService,
		AuthService:        authService,
		AuditService:       auditService,
		MetricsService:     metricsService,
		SecurityService:    securityService,
		SessionService:     sessionService,
		TOTPService:        totpService,
		ErrorLogRepo:       errorLogRepo,
		TrafficLogRepo:     trafficRepo,
		LoginLogRepo:       loginLogRepo,
		RateLimiter:        rateLimiter,
		UserPreferenceRepo: userPrefRepo,
	})

	// 创建 admin 用户
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	adminUser := &model.User{
		Username:     "admin",
		PasswordHash: string(passwordHash),
		Role:         "admin",
		Enabled:      true,
		ExpiresAt:    time.Now().AddDate(0, 0, 30),
	}
	if err := userRepo.Create(adminUser); err != nil {
		panic(err)
	}

	cleanup := func() {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	}

	return handler, db, cleanup
}

// getAuthToken 直接通过 authService 生成 token，绕过登录验证码流程
func getAuthToken(handler *APIHandler, username string) string {
	user, err := handler.userService.GetUserByUsername(username)
	if err != nil {
		panic(err)
	}
	token, _, _, _, err := handler.authService.GenerateToken(user.ID, user.Username, "127.0.0.1")
	if err != nil {
		panic(err)
	}
	return "Bearer " + token
}

// newMux 创建并注册路由
func newMux(h *APIHandler) *http.ServeMux {
	mux := http.NewServeMux()
	h.Register(mux)
	return mux
}

// parseResponse 解析 JSON 响应
func parseResponse(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	var resp map[string]interface{}
	err := json.NewDecoder(w.Body).Decode(&resp)
	assert.NoError(t, err)
	return resp
}

// getCaptchaToken 生成并验证滑块验证码，返回 captcha token
func getCaptchaToken(t *testing.T) string {
	captcha, err := utils.GenerateSliderCaptcha()
	assert.NoError(t, err)

	verified, token := utils.VerifySliderCaptcha(&utils.VerifyRequest{
		CaptchaID: captcha.CaptchaID,
		SliderX:   captcha.SliderX,
	})
	assert.True(t, verified)
	assert.NotEmpty(t, token)
	return token
}

// createTestUser 创建测试用户（直接通过 service 创建，不走 API）
func createTestUser(handler *APIHandler, username, password, role string) *model.User {
	user, err := handler.userService.CreateUserWithRole(
		username, password, role, 0, time.Now().AddDate(0, 0, 30),
	)
	if err != nil {
		panic(err)
	}
	return user
}

// createTestNode 直接在数据库中创建测试节点
func createTestNode(db *gorm.DB, nodeID, name, status string) *model.Node {
	node := &model.Node{
		ID:            nodeID,
		Name:          name,
		Address:       "127.0.0.1",
		Port:          8080,
		Status:        status,
		LastHeartbeat: time.Now(),
	}
	if err := db.Create(node).Error; err != nil {
		panic(err)
	}
	return node
}

// ============ 1. 健康检查 ============

func TestHealthCheck(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/health", nil)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.Equal(t, "healthy", resp["status"])
}

// ============ 2. 认证 ============

func TestLogin_InvalidCredentials(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	body, _ := json.Marshal(LoginRequest{
		Username: "admin",
		Password: "wrongpassword",
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
	mux.ServeHTTP(w, r)

	// 无验证码 → 400
	assert.Equal(t, http.StatusBadRequest, w.Code)
	resp := parseResponse(t, w)
	assert.False(t, resp["success"].(bool))
}

func TestLogin_NoCaptcha(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	body, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "admin123",
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLogin_ValidCredentials(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	captchaToken := getCaptchaToken(t)

	body, _ := json.Marshal(LoginRequest{
		Username:     "admin",
		Password:     "admin123",
		CaptchaToken: captchaToken,
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
	data := resp["data"].(map[string]interface{})
	assert.NotEmpty(t, data["token"])
}

func TestLogout(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestRefreshToken(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/auth/refresh", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
	data := resp["data"].(map[string]interface{})
	assert.NotEmpty(t, data["token"])
}

// ============ 3. 用户管理 ============

func TestListUsers(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/users?page=1&page_size=20", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
	data := resp["data"].(map[string]interface{})
	assert.NotNil(t, data["items"])
}

func TestCreateUser(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	body, _ := json.Marshal(map[string]interface{}{
		"username":      "newuser",
		"password":      "NewPass123!",
		"traffic_total": 1000000,
		"expire_days":   30,
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/users/", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestCreateUser_DuplicateUsername(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	body, _ := json.Marshal(map[string]interface{}{
		"username": "admin",
		"password": "NewPass123!",
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/users/", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.True(t, w.Code == http.StatusBadRequest || w.Code == http.StatusInternalServerError,
		"expected 400 or 500, got %d", w.Code)
	resp := parseResponse(t, w)
	assert.False(t, resp["success"].(bool))
}

func TestCreateUser_MissingFields(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	body, _ := json.Marshal(map[string]interface{}{
		"username": "",
		"password": "",
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/users/", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetUser(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	testUser := createTestUser(handler, "testuser", "TestPass123!", "user")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/users/"+itoa(testUser.ID), nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestUpdateUser(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	testUser := createTestUser(handler, "updateuser", "TestPass123!", "user")

	body, _ := json.Marshal(map[string]interface{}{
		"traffic_total": 2000000,
		"enabled":       true,
		"expire_days":   60,
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("PUT", "/api/v1/users/"+itoa(testUser.ID), bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestDeleteUser(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	testUser := createTestUser(handler, "deleteuser", "TestPass123!", "user")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("DELETE", "/api/v1/users/"+itoa(testUser.ID), nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

// ============ 4. 节点管理 ============

func TestListNodes(t *testing.T) {
	handler, db, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	createTestNode(db, "node-1", "Node 1", "online")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/nodes?page=1&page_size=20", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestGetNode(t *testing.T) {
	handler, db, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	createTestNode(db, "test-node", "Test Node", "online")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/nodes/test-node", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, "test-node", data["id"])
}

func TestDeleteNode(t *testing.T) {
	handler, db, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	createTestNode(db, "delete-node", "Delete Node", "online")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("DELETE", "/api/v1/nodes/delete-node", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))

	// 验证节点已被删除（重要：验证 GORM Delete 修复）
	var node model.Node
	result := db.First(&node, "id = ?", "delete-node")
	assert.Error(t, result.Error, "node should be deleted")
}

func TestGetOnlineNodes(t *testing.T) {
	handler, db, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	createTestNode(db, "online-node", "Online Node", "online")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/nodes/online", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestGetUserNodes(t *testing.T) {
	handler, db, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	createTestNode(db, "user-node", "User Node", "online")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/user/nodes", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

// ============ 5. 个人信息 ============

func TestGetProfile(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/user/profile", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, "admin", data["username"])
}

func TestChangePassword(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	body, _ := json.Marshal(map[string]string{
		"old_password": "admin123",
		"new_password": "NewStrong123!",
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/user/password", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

// ============ 6. 会话管理 ============

func TestGetMySessions(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/user/sessions", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestRevokeMySession(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	adminUser, _ := handler.userService.GetUserByUsername("admin")

	// 创建会话
	session, err := handler.sessionService.CreateSession(
		adminUser.ID, "admin", "test-token-id-revoke", "", "127.0.0.1", "test",
		time.Now().Add(1*time.Hour),
	)
	assert.NoError(t, err)

	body, _ := json.Marshal(map[string]uint{
		"session_id": session.ID,
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/user/sessions/revoke", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestListAllSessions(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/admin/sessions?page=1&page_size=20", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

// ============ 7. 限流配置 ============

func TestGetRateLimitStatus(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/admin/rate-limit/status", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestGetRateLimitConfig(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/admin/rate-limit/config", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestUpdateRateLimitConfig(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	body, _ := json.Marshal(utils.RateLimitConfig{
		GlobalEnabled:  true,
		GlobalRate:     200,
		GlobalBurst:    400,
		IPEnabled:      true,
		IPRate:         60,
		IPBurst:        120,
		UserEnabled:    true,
		UserRate:       40,
		UserBurst:      80,
		AuthEnabled:    true,
		AuthRate:       10,
		AuthBurst:      20,
		WhitelistIPs:   []string{},
		WhitelistUsers: []string{},
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/admin/rate-limit/config", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestResetRateLimit(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	body, _ := json.Marshal(map[string]string{
		"type": "all",
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/admin/rate-limit/reset", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

// ============ 8. 安全配置 ============

func TestGetSecurityConfig(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/admin/security/config", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestUpdateSecurityConfig(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	body, _ := json.Marshal(service.SecurityConfig{
		JWTExpireHours:        48,
		MaxLoginAttempts:      10,
		LockoutMinutes:        30,
		SessionTimeoutMinutes: 60,
		RequireStrongPassword: true,
		IPWhitelistEnabled:    false,
		IPWhitelist:           []string{},
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/admin/security/config", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

// ============ 9. TOTP ============

func TestGetTOTPStatus(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/user/totp/status", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestGenerateTOTPSecret(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/user/totp/generate", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
	data := resp["data"].(map[string]interface{})
	assert.NotEmpty(t, data["secret"])
}

func TestDisableTOTP(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/user/totp/disable", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

// ============ 10. 日志 ============

func TestGetErrorLogs(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/logs/errors?page=1&page_size=20", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestGetRecentErrors(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/logs/recent?limit=10", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestGetAuditLogs(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/logs/audit?page=1&page_size=20", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

// ============ 11. 仪表盘 ============

func TestGetDashboardStats(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/dashboard/stats", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
	data := resp["data"].(map[string]interface{})
	assert.NotNil(t, data["total_users"])
}

// ============ 12. 用户偏好 ============

func TestGetUserPreferences(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/user/preferences", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

func TestUpdateUserPreferences(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	body, _ := json.Marshal(map[string]interface{}{
		"remember_password": true,
		"auto_login":        false,
		"auto_connect":      true,
		"preferred_node":    "node-1",
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("PUT", "/api/v1/user/preferences", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	resp := parseResponse(t, w)
	assert.True(t, resp["success"].(bool))
}

// ============ 13. 权限控制 ============

func TestNoToken(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/users", nil)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	resp := parseResponse(t, w)
	assert.False(t, resp["success"].(bool))
}

func TestInvalidToken(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/users", nil)
	r.Header.Set("Authorization", "Bearer invalid.token.here")
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	resp := parseResponse(t, w)
	assert.False(t, resp["success"].(bool))
}

func TestPermissionDenied(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	// 创建普通用户
	createTestUser(handler, "regularuser", "UserPass123!", "user")
	token := getAuthToken(handler, "regularuser")

	// 用普通用户 token 访问 admin 接口（需要 PermUserManage 权限）
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/users", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusForbidden, w.Code)
	resp := parseResponse(t, w)
	assert.False(t, resp["success"].(bool))
}

// ============ 辅助函数 ============

// itoa 将 uint 转为 string
func itoa(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}

// ============ 13. 路由层契约（方法校验 / 分页归一化 / 响应形状） ============

// 方法策略已上移到路由表，此处锁定"错误方法必须被 405 拒绝"这一契约。
func TestRouteTable_RejectsWrongMethod(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	// /api/v1/users 只允许 GET
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/users", nil)
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	resp := parseResponse(t, w)
	assert.False(t, resp["success"].(bool))

	// /api/v1/user/sessions/revoke 只允许 POST
	w2 := httptest.NewRecorder()
	r2 := httptest.NewRequest("GET", "/api/v1/user/sessions/revoke", nil)
	r2.Header.Set("Authorization", token)
	mux.ServeHTTP(w2, r2)

	assert.Equal(t, http.StatusMethodNotAllowed, w2.Code)
}

// 非法分页参数必须被归一化，而不是原样透传。
// 契约：page<1 → 1；page_size 非数字/小于 1/超过上限 → 回落到默认值。
func TestPagination_NormalizesIllegalParams(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")

	cases := []struct {
		query      string
		expectPage float64
		expectSize float64
	}{
		{"?page=0&page_size=0", 1, DefaultPageSize},
		{"?page=-5&page_size=-1", 1, DefaultPageSize},
		{"?page=abc&page_size=xyz", 1, DefaultPageSize},
		{"?page=2&page_size=99999", 2, DefaultPageSize},
	}

	for _, tc := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/v1/users"+tc.query, nil)
		r.Header.Set("Authorization", token)
		mux.ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code, "query=%s", tc.query)
		data := parseResponse(t, w)["data"].(map[string]interface{})
		assert.Equal(t, tc.expectPage, data["page"], "query=%s", tc.query)
		assert.Equal(t, tc.expectSize, data["size"], "query=%s", tc.query)
	}
}

// 所有列表接口应共用同一响应形状：items / total / page / size。
func TestListEndpoints_ShareResponseShape(t *testing.T) {
	handler, db, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	createTestNode(db, "shape-node", "Shape Node", "online")

	for _, path := range []string{"/api/v1/users", "/api/v1/nodes", "/api/v1/admin/sessions"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Authorization", token)
		mux.ServeHTTP(w, r)

		require.Equal(t, http.StatusOK, w.Code, "path=%s", path)
		data := parseResponse(t, w)["data"].(map[string]interface{})
		for _, key := range []string{"items", "total", "page", "size"} {
			assert.Contains(t, data, key, "path=%s 缺少字段 %s", path, key)
		}
	}
}

// RevokeMySession 此前存在越权漏洞（dead code 未做归属校验），此处锁定修复。
func TestRevokeMySession_RejectsForeignSession(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	// victim 拥有一个会话
	victim := createTestUser(handler, "victim", "VictimPass123!", "user")
	require.NotZero(t, victim.ID, "victim 必须真实落库，否则本测试会因错误的理由通过")

	admin, err := handler.userService.GetUserByUsername("admin")
	require.NoError(t, err)
	require.NotEqual(t, admin.ID, victim.ID)

	victimSession, err := handler.sessionService.CreateSession(
		victim.ID, "victim", "victim-token-id", "", "127.0.0.1", "test",
		time.Now().Add(1*time.Hour),
	)
	require.NoError(t, err)
	require.Equal(t, victim.ID, victimSession.UserID)

	// attacker 用管理员令牌尝试撤销 victim 的会话
	token := getAuthToken(handler, "admin")
	body, _ := json.Marshal(map[string]uint{"session_id": victimSession.ID})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/user/sessions/revoke", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusNotFound, w.Code)
	resp := parseResponse(t, w)
	assert.False(t, resp["success"].(bool))

	// 会话必须仍然存在
	_, err = handler.sessionService.GetSessionByID(victimSession.ID)
	assert.NoError(t, err, "他人的会话不应被撤销")
}

// 不存在的会话同样返回 404，且不区分"不存在"与"不属于你"，避免信息泄露。
func TestRevokeMySession_UnknownSessionReturns404(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	body, _ := json.Marshal(map[string]uint{"session_id": 999999})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/user/sessions/revoke", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// 缺少 session_id 应被视为参数错误，而不是静默成功。
func TestRevokeMySession_RequiresSessionID(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()
	mux := newMux(handler)

	token := getAuthToken(handler, "admin")
	body, _ := json.Marshal(map[string]uint{})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/user/sessions/revoke", bytes.NewBuffer(body))
	r.Header.Set("Authorization", token)
	mux.ServeHTTP(w, r)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}
