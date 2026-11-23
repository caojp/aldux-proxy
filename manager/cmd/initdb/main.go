package main

import (
	"fmt"
	"os"
	"time"

	"aldux-proxy/manager/internal/model"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	dsn := "aldux:<DB_PASSWORD>@tcp(<DB_HOST>:3306)/aldux_proxy?charset=utf8mb4&parseTime=True&loc=Local"
	if envDSN := os.Getenv("DB_DSN"); envDSN != "" {
		dsn = envDSN
	}

	fmt.Println("Connecting to database...")
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		fmt.Printf("Failed to connect to database: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Database connected successfully!")

	fmt.Println("\nMigrating database tables...")
	err = db.AutoMigrate(
		&model.User{},
		&model.Node{},
		&model.UserConnection{},
		&model.TrafficLog{},
		&model.ErrorLog{},
		&model.SystemConfig{},
		&model.LoginLog{},
		&model.Feedback{},
		&model.FeedbackMessage{},
		&model.FeedbackAttachment{},
	)
	if err != nil {
		fmt.Printf("Failed to migrate tables: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Database migration completed!")

	fmt.Println("\nInserting default data...")

	if err := insertSystemConfigs(db); err != nil {
		fmt.Printf("Failed to insert system configs: %v\n", err)
	}

	if err := insertDefaultUsers(db); err != nil {
		fmt.Printf("Failed to insert default users: %v\n", err)
	}

	if err := insertDefaultNodes(db); err != nil {
		fmt.Printf("Failed to insert default nodes: %v\n", err)
	}

	fmt.Println("\n✅ Database initialization completed successfully!")
	fmt.Println("\nDefault accounts:")
	fmt.Println("  - Username: admin, Password: admin123 (Administrator)")
	fmt.Println("  - Username: test, Password: test123 (Test User)")
}

func insertSystemConfigs(db *gorm.DB) error {
	configs := []model.SystemConfig{
		{Key: "jwt_secret", Value: "change-this-secret-in-production-please"},
		{Key: "jwt_expire_hours", Value: "24"},
		{Key: "default_traffic_limit", Value: "53687091200"},
		{Key: "default_expire_days", Value: "365"},
		{Key: "max_connections_per_user", Value: "10"},
		{Key: "session_timeout_seconds", Value: "86400"},
		{Key: "heartbeat_interval_seconds", Value: "30"},
		{Key: "traffic_report_interval_seconds", Value: "30"},
		{Key: "log_report_interval_seconds", Value: "10"},
	}

	for _, cfg := range configs {
		var existing model.SystemConfig
		result := db.Where("key = ?", cfg.Key).First(&existing)
		if result.Error == gorm.ErrRecordNotFound {
			if err := db.Create(&cfg).Error; err != nil {
				fmt.Printf("  Warning: Failed to create config '%s': %v\n", cfg.Key, err)
			} else {
				fmt.Printf("  Created config: %s\n", cfg.Key)
			}
		} else if result.Error == nil {
			fmt.Printf("  Config already exists: %s\n", cfg.Key)
		}
	}

	return nil
}

func insertDefaultUsers(db *gorm.DB) error {
	hashedAdminPass, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	hashedTestPass, err := bcrypt.GenerateFromPassword([]byte("test123"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	users := []model.User{
		{
			Username:     "admin",
			PasswordHash: string(hashedAdminPass),
			Email:        "admin@aldux-proxy.com",
			Role:         model.RoleAdmin,
			TrafficTotal: 0,
			Enabled:      true,
			ExpiresAt:    time.Now().AddDate(10, 0, 0),
		},
		{
			Username:     "test",
			PasswordHash: string(hashedTestPass),
			Email:        "test@aldux-proxy.com",
			Role:         model.RoleUser,
			TrafficTotal: 10 * 1024 * 1024 * 1024,
			Enabled:      true,
			ExpiresAt:    time.Now().AddDate(0, 0, 30),
		},
	}

	for _, user := range users {
		var existing model.User
		result := db.Where("username = ?", user.Username).First(&existing)
		if result.Error == gorm.ErrRecordNotFound {
			if err := db.Create(&user).Error; err != nil {
				fmt.Printf("  Warning: Failed to create user '%s': %v\n", user.Username, err)
			} else {
				fmt.Printf("  Created user: %s\n", user.Username)
			}
		} else if result.Error == nil {
			fmt.Printf("  User already exists: %s\n", user.Username)
		}
	}

	return nil
}

func insertDefaultNodes(db *gorm.DB) error {
	nodes := []model.Node{
		{
			ID:             "node-001",
			Name:           "Default Node",
			Address:        "127.0.0.1",
			Port:           8443,
			Location:       "Local",
			NodeSecret:     "node-secret-001-change-me",
			MaxConnections: 1000,
			Status:         "offline",
		},
		{
			ID:             "node-002",
			Name:           "US Node",
			Address:        "192.168.1.100",
			Port:           8443,
			Location:       "US",
			NodeSecret:     "node-secret-002-change-me",
			MaxConnections: 1000,
			Status:         "offline",
		},
	}

	for _, node := range nodes {
		var existing model.Node
		result := db.Where("id = ?", node.ID).First(&existing)
		if result.Error == gorm.ErrRecordNotFound {
			if err := db.Create(&node).Error; err != nil {
				fmt.Printf("  Warning: Failed to create node '%s': %v\n", node.ID, err)
			} else {
				fmt.Printf("  Created node: %s\n", node.ID)
			}
		} else if result.Error == nil {
			fmt.Printf("  Node already exists: %s\n", node.ID)
		}
	}

	return nil
}
