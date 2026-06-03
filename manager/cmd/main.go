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

// corsMiddleware 处理 CORS 跨域请求
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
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

		// 检查文件是否存在
		path := filepath.Join(webDir, r.URL.Path)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			// 文件不存在，返回 index.html
			http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
			return
		}

		// 文件存在，正常提供
		fs.ServeHTTP(w, r)
	})
}

func main() {
	configPath := flag.String("config", "", "Path to configuration file")
	flag.Parse()

	var cfg *config.ManagerConfig
	var err error

	if *configPath != "" {
		cfg, err = config.LoadManagerConfig(*configPath)
		if err != nil {
			fmt.Printf("Failed to load config: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Loaded config from %s\n", *configPath)
	} else {
		// 使用默认配置 + 环境变量覆盖
		cfg = config.NewDefaultManagerConfig()
		fmt.Println("Using default configuration with environment variable overrides")
	}

	// 连接数据库
	db, err := gorm.Open(mysql.Open(cfg.Database.DSN), &gorm.Config{})
	if err != nil {
		fmt.Printf("Failed to connect to database: %v\n", err)
		os.Exit(1)
	}

	// 自动迁移数据库表
	db.AutoMigrate(
		&model.User{},
		&model.Node{},
		&model.UserConnection{},
		&model.TrafficLog{},
		&model.ErrorLog{},
		&model.LoginLog{},
		&model.AuditLog{},
		&model.SystemConfig{},
	)

	// 初始化仓库
	userRepo := repository.NewUserRepository(db)
	nodeRepo := repository.NewNodeRepository(db)
	connRepo := repository.NewConnectionRepository(db)
	trafficRepo := repository.NewTrafficLogRepository(db)
	errorLogRepo := repository.NewErrorLogRepository(db)
	systemConfigRepo := repository.NewSystemConfigRepository(db)

	// JWT 配置
	jwtSecret := cfg.JWT.Secret
	if jwtSecret == "" {
		fmt.Println("WARNING: JWT_SECRET environment variable not set! Using insecure default.")
		fmt.Println("Please set JWT_SECRET to a secure random string (at least 32 characters).")
		jwtSecret = "your-secret-key-change-in-production-please-use-env-var"
	}

	// 初始化服务
	metricsService := service.NewMetricsService()
	auditService := service.NewAuditService(db)
	securityService := service.NewSecurityService(systemConfigRepo)
	userService := service.NewUserService(userRepo, connRepo, nodeRepo)
	nodeService := service.NewNodeService(nodeRepo, connRepo, trafficRepo, errorLogRepo)
	authService, err := service.NewAuthService(jwtSecret, cfg.JWT.ExpireHours, auditService)
	if err != nil {
		fmt.Printf("Failed to create auth service: %v\n", err)
		os.Exit(1)
	}

	// 初始化API限流器
	rateLimiter := utils.NewAPIRateLimiter(nil)

	// 初始化API处理器
	apiHandler := api.NewAPIHandler(userService, nodeService, authService, auditService, metricsService, securityService, errorLogRepo, rateLimiter)

	// 初始化gRPC服务
	grpcServer := grpc.NewNodeGRPCServer(userService, nodeService, authService)

	// 启动gRPC服务
	go func() {
		var err error
		if cfg.GRPC.CertFile != "" && cfg.GRPC.KeyFile != "" {
			err = grpcServer.StartWithTLS(cfg.Server.GRPCAddr, cfg.GRPC.CertFile, cfg.GRPC.KeyFile, cfg.GRPC.CAFile)
		} else {
			err = grpcServer.Start(cfg.Server.GRPCAddr)
		}
		if err != nil {
			fmt.Printf("gRPC server error: %v\n", err)
		}
	}()
	if cfg.GRPC.CertFile != "" && cfg.GRPC.KeyFile != "" {
		fmt.Printf("gRPC server (TLS enabled) started on %s\n", cfg.Server.GRPCAddr)
	} else {
		fmt.Printf("gRPC server (plaintext) started on %s\n", cfg.Server.GRPCAddr)
	}

	// 启动HTTP API服务
	httpAddr := cfg.Server.HTTPAddr

	// 创建 API mux
	apiMux := http.NewServeMux()
	apiHandler.Register(apiMux)

	// 创建根 mux
	rootMux := http.NewServeMux()

	// 静态文件服务（管理面板）
	webDir := "./web-admin/dist"
	if _, err := os.Stat(webDir); err == nil {
		fs := http.FileServer(http.Dir(webDir))
		rootMux.Handle("/", spaHandler(apiMux, fs, webDir))
	} else {
		// 没有前端文件，只提供 API
		rootMux.Handle("/", apiMux)
	}

	// 用 CORS 中间件包装
	handler := corsMiddleware(rootMux)

	fmt.Printf("Manager Server starting on %s...\n", httpAddr)
	go func() {
		if err := http.ListenAndServe(httpAddr, handler); err != nil {
			fmt.Printf("HTTP server error: %v\n", err)
		}
	}()
	fmt.Printf("HTTP API server started on %s\n", httpAddr)

	// 等待退出信号
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	fmt.Println("Shutting down...")
}
