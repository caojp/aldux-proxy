package main

import (
	"aldux-proxy/manager/internal/api"
	"aldux-proxy/manager/internal/grpc"
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"aldux-proxy/manager/internal/service"
	"aldux-proxy/pkg/config"
	"aldux-proxy/pkg/utils"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"path/filepath"
	"strings"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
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

func main() {
	if err := run(); err != nil {
		fmt.Printf("Manager server failed: %v\n", err)
		os.Exit(1)
	}
}

// run 是 main 的实际逻辑：加载配置 → 连库 → 装配依赖 → 启动 gRPC/HTTP → 等信号。
// 拆出来是为了让每一步的失败都能用 error 表达，而不是散落一堆 os.Exit(1)。
func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	db, err := openDatabase(cfg)
	if err != nil {
		return err
	}

	app, err := buildApp(cfg, db)
	if err != nil {
		return err
	}

	startGRPCServer(cfg, app.grpcServer)
	startHTTPServer(cfg, app.apiHandler)

	waitForShutdown()
	return nil
}

// loadConfig 解析 -config 参数并加载配置。
// 未指定路径时使用默认值，由环境变量覆盖。
func loadConfig() (*config.ManagerConfig, error) {
	configPath := flag.String("config", "", "Path to configuration file")
	flag.Parse()

	if *configPath == "" {
		fmt.Println("Using default configuration with environment variable overrides")
		return config.NewDefaultManagerConfig(), nil
	}

	cfg, err := config.LoadManagerConfig(*configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	fmt.Printf("Loaded config from %s\n", *configPath)
	return cfg, nil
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
}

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

	if err := db.AutoMigrate(modelsToMigrate...); err != nil {
		fmt.Printf("WARNING: database auto-migration failed: %v\n", err)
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
	systemConfig   *repository.SystemConfigRepository
	session        *repository.SessionRepository
	userPreference *repository.UserPreferenceRepository
}

func newRepositories(db *gorm.DB) repositories {
	return repositories{
		user:           repository.NewUserRepository(db),
		node:           repository.NewNodeRepository(db),
		connection:     repository.NewConnectionRepository(db),
		traffic:        repository.NewTrafficLogRepository(db),
		errorLog:       repository.NewErrorLogRepository(db),
		systemConfig:   repository.NewSystemConfigRepository(db),
		session:        repository.NewSessionRepository(db),
		userPreference: repository.NewUserPreferenceRepository(db),
	}
}

// insecureDevJWTSecret 是未配置 JWT_SECRET 时的兜底密钥，仅可用于开发。
const insecureDevJWTSecret = "dev-only-insecure-key-change-in-production-please-use-env-var"

// resolveJWTSecret 取 JWT 密钥；未配置时回退到开发用默认值并大声警告。
func resolveJWTSecret(cfg *config.ManagerConfig) string {
	if cfg.JWT.Secret != "" {
		return cfg.JWT.Secret
	}

	fmt.Println("========================================================================")
	fmt.Println("WARNING: JWT_SECRET environment variable not set!")
	fmt.Println("Using insecure default key - this is ONLY acceptable for development!")
	fmt.Println("Please set JWT_SECRET to a secure random string (at least 32 characters).")
	fmt.Println("========================================================================")
	return insecureDevJWTSecret
}

// app 汇总启动期构造出来的 HTTP / gRPC 入口。
type app struct {
	apiHandler *api.APIHandler
	grpcServer *grpc.NodeGRPCServer
}

// buildApp 装配 仓库层 → 服务层 → API/gRPC 处理器。
func buildApp(cfg *config.ManagerConfig, db *gorm.DB) (*app, error) {
	repos := newRepositories(db)

	metricsService := service.NewMetricsService()
	auditService := service.NewAuditService(db)
	securityService := service.NewSecurityService(repos.systemConfig)
	userService := service.NewUserService(repos.user, repos.connection, repos.node)
	nodeService := service.NewNodeService(repos.node, repos.connection, repos.traffic, repos.errorLog)
	sessionService := service.NewSessionService(repos.session)
	totpService := service.NewTOTPService(repos.user, "Aldux Proxy")

	authService, err := service.NewAuthService(resolveJWTSecret(cfg), cfg.JWT.ExpireHours, auditService, repos.user)
	if err != nil {
		return nil, fmt.Errorf("failed to create auth service: %w", err)
	}

	// 启动会话清理任务
	sessionService.StartCleanup()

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
		RateLimiter:        utils.NewAPIRateLimiter(nil),
		UserPreferenceRepo: repos.userPreference,
	})

	return &app{
		apiHandler: apiHandler,
		grpcServer: grpc.NewNodeGRPCServer(userService, nodeService, authService),
	}, nil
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
			fmt.Printf("gRPC server error: %v\n", err)
		}
	}()

	if tlsEnabled {
		fmt.Printf("gRPC server (TLS enabled) started on %s\n", addr)
	} else {
		fmt.Printf("gRPC server (plaintext) started on %s\n", addr)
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
	fmt.Printf("Manager Server starting on %s...\n", addr)

	go func() {
		if err := http.ListenAndServe(addr, corsMiddleware(corsAllowedOrigins(), rootMux)); err != nil {
			fmt.Printf("HTTP server error: %v\n", err)
		}
	}()

	fmt.Printf("HTTP API server started on %s\n", addr)
}

// waitForShutdown 阻塞直到收到 SIGINT / SIGTERM。
func waitForShutdown() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	fmt.Println("Shutting down...")
}
