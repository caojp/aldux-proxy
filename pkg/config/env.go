package config

import (
	"os"
	"strconv"
)

// 本文件提供「环境变量覆盖配置项」的共用原语。
//
// 这套 `if v := os.Getenv(key); v != "" { ... }` 骨架此前在三个包里各写了一遍：
//   - pkg/config/manager_config.go   （12 处）
//   - node/internal/config/loader.go （14 处，已自带私有 helper）
//   - client/internal/config/loader.go（8 处，全部内联）
//
// 统一到这里之后，各包只需一行声明「哪个环境变量覆盖哪个字段」。

// EnvString 环境变量存在且非空时覆盖 dst。
func EnvString(key string, dst *string) {
	if v := os.Getenv(key); v != "" {
		*dst = v
	}
}

// EnvInt64 环境变量存在且能解析为 int64 时覆盖 dst，解析失败则保留原值。
func EnvInt64(key string, dst *int64) {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			*dst = n
		}
	}
}

// EnvIntMin 环境变量能解析为整数且不小于 min 时覆盖 dst，否则保留原值。
// 下界用于挡住端口号 0/负数这类明显非法的输入。
func EnvIntMin(key string, dst *int, min int) {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= min {
			*dst = n
		}
	}
}

// EnvBool 环境变量存在时按 "true" / "1" 覆盖 dst（其余值一律视为 false）。
func EnvBool(key string, dst *bool) {
	if v := os.Getenv(key); v != "" {
		*dst = v == "true" || v == "1"
	}
}
