package main

import (
	"aldux-proxy/manager/internal/api"
	"aldux-proxy/manager/internal/grpc"
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"aldux-proxy/manager/internal/service"
	"aldux-proxy/pkg/config"
	"aldux-proxy/pkg/console"
	"aldux-proxy/pkg/utils"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 各子模块的日志器，统一输出为“时间戳 + 高亮级别标签 + 模块标签 + 消息”。
var (
	logManager   = console.New("Manager")
	logConfig    = console.New("Config")
	logDatabase  = console.New("Database")
	logCSRF      = console.New("CSRF")
	logRetention = console.New("LogRetention")
	logJWT       = console.New("JWT")
	logSMTP      = console.New("SMTP")
	logGRPC      = console.New("gRPC")
	logHTTP      = console.New("HTTP")
)

// defaultAllowedOrigins 是允许「携带凭据」跨域访问的 Origin 白名单。
//
// 桌面端与 web-admin 都使用 Authorization: Bearer 认证、不依赖 cookie，
// 所以正常部署无需扩充这个列表。确实需要携带 cookie 跨域的部署，用
// ALDUX_CORS_ORIGINS 环境变量追加（逗号分隔）。
var defaultAllowedOrigins = []string{
	"http://localhost:3000",
	"http://localhost:5173",
	"http://127.0.0.1:3000",
	"http://127.0.0.1:5173",
}

// corsOriginsEnv 用于追加允许携带凭据跨域的 Origin（逗号分隔）。
const corsOriginsEnv = "ALDUX_CORS_ORIGINS"

// corsAllowedOrigins 构建生效的白名单：内置默认值 + ALDUX_CORS_ORIGINS 追加项。
func corsAllowedOrigins() map[string]bool {
	allowed := make(map[string]bool, len(defaultAllowedOrigins))
	for _, o := range defaultAllowedOrigins {
		allowed[o] = true
	}
	for _, o := range strings.Split(os.Getenv(corsOriginsEnv), ",") {
		if o = strings.TrimSpace(o); o != "" {
			allowed[o] = true
		}
	}
	return allowed
}

// corsMiddleware 处理 CORS 跨域请求。
//
// 分两档，目的是既不放行「任意站点携带凭据调用管理接口」，又不打断使用
// Bearer Token 的客户端——桌面端生产环境用 loadFile 加载，页面来源是
// file://（Origin 为 null），这类来源无法安全地放进白名单。
//
//   - 白名单内的 Origin：回显该 Origin，并允许携带凭据（cookie）。
//   - 其余 Origin 且路径在 /api/ 下：只回 Access-Control-Allow-Origin: *，
//     且不声明 Allow-Credentials。浏览器仍允许读取响应，但不会附带 cookie，
//     因此第三方站点无法冒用已登录用户的身份。Authorization 头由脚本显式
//     设置，不属于 CORS 语义中的「凭据」，故 * 足以让 Bearer 客户端工作。
//   - 静态资源路径：不下发任何 CORS 头。
func corsMiddleware(allowed map[string]bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")

		// 响应内容随 Origin 变化，必须声明 Vary，否则中间缓存可能把
		// A 站点的 CORS 头复用给 B 站点。
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Max-Age", "86400")

		switch {
		case origin != "" && allowed[origin]:
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		case strings.HasPrefix(r.URL.Path, "/api/"):
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// csrfEnforceEnv 环境变量：置 "1" 时对可疑跨站变更请求返回 403，否则仅记录警告。
//
// 当前认证体系为 Authorization: Bearer（浏览器不会自动附带 Authorization 头），
// 跨站请求伪造实际风险较低；因此默认 log-only，避免误伤合法客户端。
const csrfEnforceEnv = "ALDUX_CSRF_ENFORCE"

// originSameHost 判断请求的 Origin（scheme://host[:port]）是否与请求 Host（host[:port]）同源。
// 用于放行 web-admin 同源部署（Manager 直接托管面板前端）的变更请求。
func originSameHost(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, host)
}

// csrfProtect 对变更类请求（POST/PUT/DELETE）做跨站来源校验，补齐 CSRF 保护。
//
// 放行规则：
//   - 无 Origin：非浏览器客户端（curl / CLI / Go 客户端），放行；
//   - Origin 为 "null"：Electron 生产环境 file:// 页面发出的请求，放行；
//   - Origin 与 Host 同源：web-admin 与 Manager 同源部署，放行；
//   - Origin 在白名单内：开发环境等已配置来源，放行；
//   - 其余：默认仅记录警告；设置 ALDUX_CSRF_ENFORCE=1 后返回 403 阻断。
func csrfProtect(allowed map[string]bool, next http.Handler) http.Handler {
	enforce := os.Getenv(csrfEnforceEnv) == "1"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodDelete:
		default:
			// GET 等只读请求不做来源校验
			next.ServeHTTP(w, r)
			return
		}

		origin := r.Header.Get("Origin")
		if origin == "" || origin == "null" || originSameHost(origin, r.Host) || allowed[origin] {
			next.ServeHTTP(w, r)
			return
		}

		if enforce {
			logCSRF.Warn("blocking cross-origin request",
				"method", r.Method, "path", r.URL.Path, "origin", origin)
			http.Error(w, "Cross-origin request blocked (CSRF protection)", http.StatusForbidden)
			return
		}

		logCSRF.Warn("cross-origin request",
			"method", r.Method, "path", r.URL.Path, "origin", origin, "enforce_env", csrfEnforceEnv)
		next.ServeHTTP(w, r)
	})
}

// spaHandler 处理 SPA 单页应用路由，将所有非 API 请求返回 index.html
func spaHandler(apiHandler http.Handler, fs http.Handler, webDir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// API 请求直接转发给 API handler
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/metrics") {
			apiHandler.ServeHTTP(w, r)
			return
		}

		// 根路径直接返回 index.html
		if r.URL.Path == "/" || r.URL.Path == "" {
			http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
			return
		}

		// 清理路径，防止路径遍历攻击
		cleanPath := filepath.Clean(r.URL.Path)
		if cleanPath == ".." || strings.HasPrefix(cleanPath, "../") {
			http.Error(w, "Invalid path", http.StatusBadRequest)
			return
		}

		// 检查文件是否存在（使用清理后的路径）
		path := filepath.Join(webDir, cleanPath)
		relPath, err := filepath.Rel(webDir, path)
		if err != nil || strings.HasPrefix(relPath, "..") {
			http.Error(w, "Invalid path", http.StatusBadRequest)
			return
		}

		if _, err := os.Stat(path); os.IsNotExist(err) {
			// 文件不存在，返回 index.html（SPA 路由）
			http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
			return
		}

		// 文件存在，正常提供
		fs.ServeHTTP(w, r)
	})
}

// startLogRetentionCleanup 启动日志保留清理：每日凌晨 03:00 执行一次。
// 错误日志/登录日志保留 90 天，审计日志保留 180 天；清理失败仅记录，不阻塞服务。
func startLogRetentionCleanup(repos repositories, auditSvc *service.AuditService) {
	go func() {
		for {
			now := time.Now()
			next := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, now.Location())
			if !next.After(now) {
				next = next.AddDate(0, 0, 1)
			}
			time.Sleep(time.Until(next))

			errorCutoff := time.Now().AddDate(0, 0, -90)
			loginCutoff := time.Now().AddDate(0, 0, -90)
			if n, err := repos.errorLog.CleanupOld(errorCutoff); err == nil {
				logRetention.Info("error_logs cleaned", "rows", n)
			}
			if n, err := repos.loginLog.CleanupOld(loginCutoff); err == nil {
				logRetention.Info("login_logs cleaned", "rows", n)
			}
			if auditSvc != nil {
				if err := auditSvc.CleanupOldLogs(180); err == nil {
					logRetention.Info("audit_logs cleaned")
				}
			}
		}
	}()
}

func main() {
	if err := run(); err != nil {
		logManager.Error("manager server failed", "error", err)
		os.Exit(1)
	}
}

// run 是 main 的实际逻辑：加载配置 → 连库 → 装配依赖 → 启动 gRPC/HTTP → 等信号。
// 拆出来是为了让每一步的失败都能用 error 表达，而不是散落一堆 os.Exit(1)。
func run() error {
	cfg, cfgPath, err := loadConfig()
	if err != nil {
		return err
	}

	db, err := openDatabase(cfg)
	if err != nil {
		return err
	}

	app, err := buildApp(cfg, cfgPath, db)
	if err != nil {
		return err
	}

	startGRPCServer(cfg, app.grpcServer)
	startHTTPServer(cfg, app.apiHandler)

	waitForShutdown()
	return nil
}

// loadConfig 解析 -config 参数并加载配置。
// 未指定路径时使用默认值，由环境变量覆盖。返回配置文件路径（为空表示默认配置模式）。
func loadConfig() (*config.ManagerConfig, string, error) {
	configPath := flag.String("config", "", "Path to configuration file")
	flag.Parse()

	if *configPath == "" {
		logConfig.Info("using default configuration with environment variable overrides")
		return config.NewDefaultManagerConfig(), "", nil
	}

	cfg, err := config.LoadManagerConfig(*configPath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to load config: %w", err)
	}
	logConfig.Info("loaded config", "path", *configPath)
	return cfg, *configPath, nil
}

// modelsToMigrate 是需要自动迁移的表结构。
var modelsToMigrate = []any{
	&model.User{},
	&model.Node{},
	&model.UserConnection{},
	&model.TrafficLog{},
	&model.ErrorLog{},
	&model.LoginLog{},
	&model.AuditLog{},
	&model.SystemConfig{},
	&model.UserSession{},
	&model.UserPreference{},
	&model.Feedback{},
	&model.FeedbackMessage{},
	&model.FeedbackAttachment{},
}

// dbPoolMaxOpenConns 等为数据库连接池参数，按架构评审建议配置：
// 高并发下避免连接耗尽，同时及时回收空闲连接与过期连接。
const (
	dbPoolMaxOpenConns    = 100
	dbPoolMaxIdleConns    = 25
	dbPoolConnMaxLifetime = 1 * time.Hour
	dbPoolConnMaxIdleTime = 30 * time.Minute
)

// openDatabase 连接 MySQL 并自动迁移表结构。
//
// AutoMigrate 的返回值在旧实现里被完全丢弃，这里改为打印出来。刻意不中断启动：
// 迁移失败时服务仍能起来（每个请求会在数据层报错），保留原有可用性语义，
// 同时让这个原本静默的失败至少可见。
func openDatabase(cfg *config.ManagerConfig) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// 连接池配置（架构评审 P0 遗留项）：限制最大连接数、设置空闲与连接生命周期，
	// 避免高并发下数据库连接耗尽，并让连接定期换新。
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(dbPoolMaxOpenConns)
		sqlDB.SetMaxIdleConns(dbPoolMaxIdleConns)
		sqlDB.SetConnMaxLifetime(dbPoolConnMaxLifetime)
		sqlDB.SetConnMaxIdleTime(dbPoolConnMaxIdleTime)
	} else {
		logDatabase.Warn("failed to get underlying sql.DB for pool config", "error", err)
	}

	if err := db.AutoMigrate(modelsToMigrate...); err != nil {
		logDatabase.Warn("database auto-migration failed", "error", err)
	}

	return db, nil
}

// repositories 汇总全部数据访问层实例，避免在装配代码里传一长串局部变量。
type repositories struct {
	user           *repository.UserRepository
	node           *repository.NodeRepository
	connection     *repository.ConnectionRepository
	traffic        *repository.TrafficLogRepository
	errorLog       *repository.ErrorLogRepository
	loginLog       *repository.LoginLogRepository
	systemConfig   *repository.SystemConfigRepository
	session        *repository.SessionRepository
	userPreference *repository.UserPreferenceRepository
	feedback       *repository.FeedbackRepository
}

func newRepositories(db *gorm.DB) repositories {
	return repositories{
		user:           repository.NewUserRepository(db),
		node:           repository.NewNodeRepository(db),
		connection:     repository.NewConnectionRepository(db),
		traffic:        repository.NewTrafficLogRepository(db),
		errorLog:       repository.NewErrorLogRepository(db),
		loginLog:       repository.NewLoginLogRepository(db),
		systemConfig:   repository.NewSystemConfigRepository(db),
		session:        repository.NewSessionRepository(db),
		userPreference: repository.NewUserPreferenceRepository(db),
		feedback:       repository.NewFeedbackRepository(db),
	}
}

// insecureDevJWTSecret 是未配置 JWT_SECRET 时的兜底密钥，仅可用于开发。
const insecureDevJWTSecret = "dev-only-insecure-key-change-in-production-please-use-env-var"

// resolveJWTSecret 取 JWT 密钥；未配置时回退到开发用默认值并大声警告。
func resolveJWTSecret(cfg *config.ManagerConfig) string {
	if cfg.JWT.Secret != "" {
		return cfg.JWT.Secret
	}

	logJWT.Warn("JWT_SECRET environment variable not set")
	logJWT.Warn("using insecure default key, only acceptable for development")
	logJWT.Warn("please set JWT_SECRET to a secure random string (at least 32 characters)")
	return insecureDevJWTSecret
}

// loadRSAPrivateKey 从 PEM 文件加载 RSA 私钥，兼容 PKCS1（RSA PRIVATE KEY）与 PKCS8（PRIVATE KEY）。
func loadRSAPrivateKey(path string) (*rsa.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("no PEM block found in key file")
	}

	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("failed to parse RSA private key (expected PKCS1 or PKCS8 PEM)")
	}
	rsaKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key is not RSA")
	}
	return rsaKey, nil
}

// app 汇总启动期构造出来的 HTTP / gRPC 入口。
type app struct {
	apiHandler *api.APIHandler
	grpcServer *grpc.NodeGRPCServer
}

// buildApp 装配 仓库层 → 服务层 → API/gRPC 处理器。
func buildApp(cfg *config.ManagerConfig, cfgPath string, db *gorm.DB) (*app, error) {
	repos := newRepositories(db)

	metricsService := service.NewMetricsService()
	auditService := service.NewAuditService(db)
	securityService := service.NewSecurityService(repos.systemConfig)
	userService := service.NewUserService(repos.user, repos.connection, repos.node)
	nodeService := service.NewNodeService(repos.node, repos.connection, repos.traffic, repos.errorLog, repos.user)
	sessionService := service.NewSessionService(repos.session)
	totpService := service.NewTOTPService(repos.user, "Aldux Proxy")

	authService, err := service.NewAuthService(resolveJWTSecret(cfg), cfg.JWT.ExpireHours, auditService, repos.user)
	if err != nil {
		return nil, fmt.Errorf("failed to create auth service: %w", err)
	}

	// JWT 非对称签名：配置了 RSA 私钥则切换为 RS256 签发/验证（旧 HS256 Token 将失效，用户需重新登录）。
	// 未配置时保持 HS256（密钥长度由 auth_service 强制 ≥32 字节）。
	if cfg.JWT.RSAPrivateKeyFile != "" {
		key, err := loadRSAPrivateKey(cfg.JWT.RSAPrivateKeyFile)
		if err != nil {
			return nil, fmt.Errorf("failed to load JWT RSA private key: %w", err)
		}
		authService.SetRSAPrivateKey(key)
		logJWT.Info("signing method", "algorithm", "RS256", "key_file", cfg.JWT.RSAPrivateKeyFile)
	} else {
		logJWT.Info("signing method", "algorithm", "HS256",
			"hint", "set jwt.rsa_private_key_file / JWT_RSA_PRIVATE_KEY_FILE to switch to RS256")
	}

	// 启动会话清理任务
	sessionService.StartCleanup()

	// 启动日志保留清理任务（每天凌晨 03:00：错误/登录日志保留 90 天，审计日志保留 180 天）
	startLogRetentionCleanup(repos, auditService)

	apiHandler := api.NewAPIHandler(api.HandlerDeps{
		UserService:        userService,
		NodeService:        nodeService,
		AuthService:        authService,
		AuditService:       auditService,
		MetricsService:     metricsService,
		SecurityService:    securityService,
		SessionService:     sessionService,
		TOTPService:        totpService,
		ErrorLogRepo:       repos.errorLog,
		TrafficLogRepo:     repos.traffic,
		LoginLogRepo:       repos.loginLog,
		RateLimiter:        utils.NewAPIRateLimiter(nil),
		UserPreferenceRepo: repos.userPreference,
		FeedbackRepo:       repos.feedback,
	})
	// 配置热加载（管理员端点 /api/v1/admin/config/reload）
	apiHandler.SetConfigReloader(buildConfigReloader(cfgPath, authService))

	// 到期提醒邮件：配置了 SMTP 才启动（每日定时扫描即将过期用户）
	if cfg.SMTP.Host != "" && cfg.SMTP.FromEmail != "" {
		notifier := utils.NewEmailNotifier(utils.EmailConfig{
			SMTPHost:   cfg.SMTP.Host,
			SMTPPort:   cfg.SMTP.Port,
			Username:   cfg.SMTP.Username,
			Password:   cfg.SMTP.Password,
			FromEmail:  cfg.SMTP.FromEmail,
			FromName:   cfg.SMTP.FromName,
			UseTLS:     cfg.SMTP.UseTLS,
			SkipVerify: cfg.SMTP.SkipVerify,
		})
		expiryNotifier := service.NewExpiryNotifier(notifier, repos.user, cfg.SMTP.ExpiryReminderDays)
		expiryNotifier.Start()
		logSMTP.Info("expiry email notifier started", "daily_at", "02:00", "reminder_days", cfg.SMTP.ExpiryReminderDays)
	} else {
		logSMTP.Warn("smtp not configured, expiry email notifier disabled")
	}

	return &app{
		apiHandler: apiHandler,
		grpcServer: grpc.NewNodeGRPCServer(userService, nodeService, authService),
	}, nil
}

// buildConfigReloader 构造配置热加载函数（架构评审 1.2 热加载遗留项）。
//
// 重新读取配置文件并应用"可热更项"；其余配置变更需重启生效，在返回体中标注。
// 当前可热更项：登录尝试次数与锁定策略（auth_service 提供运行期更新能力）。
func buildConfigReloader(cfgPath string, authService *service.AuthService) func() map[string]interface{} {
	return func() map[string]interface{} {
		if cfgPath == "" {
			return map[string]interface{}{
				"reloaded":        []string{},
				"restartRequired": []string{},
				"errors":          []string{"no config file to reload (running with defaults)"},
			}
		}

		newCfg, err := config.LoadManagerConfig(cfgPath)
		if err != nil {
			return map[string]interface{}{
				"reloaded":        []string{},
				"restartRequired": []string{},
				"errors":          []string{fmt.Sprintf("reload failed: %v", err)},
			}
		}

		authService.UpdateSecuritySettings(
			newCfg.Security.LoginAttempts.MaxAttempts,
			newCfg.Security.LoginAttempts.LockoutMinutes,
		)

		return map[string]interface{}{
			"reloaded": []string{
				"security.login_attempts.max_attempts",
				"security.login_attempts.lockout_minutes",
			},
			"restartRequired": []string{
				"jwt.secret", "jwt.rsa_private_key_file", "grpc.cert_file",
				"database.dsn", "redis", "server.http_addr", "server.grpc_addr",
				"smtp", "logging",
			},
			"errors": []string{},
		}
	}
}

// startGRPCServer 在后台启动节点接入用的 gRPC 服务。
func startGRPCServer(cfg *config.ManagerConfig, server *grpc.NodeGRPCServer) {
	// 证书与私钥都配置了才走 TLS；旧实现在 goroutine 内外各算了一次同样的条件。
	tlsEnabled := cfg.GRPC.CertFile != "" && cfg.GRPC.KeyFile != ""
	addr := cfg.Server.GRPCAddr

	go func() {
		var err error
		if tlsEnabled {
			err = server.StartWithTLS(addr, cfg.GRPC.CertFile, cfg.GRPC.KeyFile, cfg.GRPC.CAFile)
		} else {
			err = server.Start(addr)
		}
		if err != nil {
			logGRPC.Error("server error", "error", err)
		}
	}()

	if tlsEnabled {
		logGRPC.Info("server started", "address", addr, "tls", true)
	} else {
		logGRPC.Info("server started", "address", addr, "tls", false)
	}
}

// webAdminDir 是构建产物所在的目录，存在时由 Manager 一并托管前端。
const webAdminDir = "./web-admin/dist"

// startHTTPServer 在后台启动 HTTP API，并在前端产物存在时托管 SPA。
func startHTTPServer(cfg *config.ManagerConfig, apiHandler *api.APIHandler) {
	apiMux := http.NewServeMux()
	apiHandler.Register(apiMux)

	rootMux := http.NewServeMux()
	if _, err := os.Stat(webAdminDir); err == nil {
		fs := http.FileServer(http.Dir(webAdminDir))
		rootMux.Handle("/", spaHandler(apiMux, fs, webAdminDir))
	} else {
		// 没有前端产物，只提供 API
		rootMux.Handle("/", apiMux)
	}

	addr := cfg.Server.HTTPAddr
	logHTTP.Info("manager server starting", "address", addr)

	allowed := corsAllowedOrigins()
	handler := corsMiddleware(allowed, csrfProtect(allowed, rootMux))
	go func() {
		// 中间件顺序：CORS（下发跨域头）→ CSRF（变更类请求来源校验）→ 业务路由
		if cfg.Server.HTTPSCertFile != "" && cfg.Server.HTTPSKeyFile != "" {
			// 配置了证书，用 HTTPS
			logHTTP.Info("https enabled", "cert", cfg.Server.HTTPSCertFile)
			if err := http.ListenAndServeTLS(addr, cfg.Server.HTTPSCertFile, cfg.Server.HTTPSKeyFile, handler); err != nil {
				logHTTP.Error("https server error", "error", err)
			}
		} else {
			// 没有配置证书，用明文 HTTP
			if err := http.ListenAndServe(addr, handler); err != nil {
				logHTTP.Error("http server error", "error", err)
			}
		}
	}()

	if cfg.Server.HTTPSCertFile != "" && cfg.Server.HTTPSKeyFile != "" {
		logHTTP.Info("https api server started", "address", addr)
	} else {
		logHTTP.Info("http api server started", "address", addr)
	}
}

// waitForShutdown 阻塞直到收到 SIGINT / SIGTERM。
func waitForShutdown() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	logManager.Info("shutting down")
}
