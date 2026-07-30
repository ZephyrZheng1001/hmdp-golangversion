package config

import (
	"gin_study/internal/utils"
	"os"
	"path/filepath"
	"strconv"

	"github.com/go-redis/redis/v8"
)

type Config struct {
	ServerAddr     string
	MySQLDSN       string
	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	ImageUploadDir string
}

func Load() Config {
	return Config{
		ServerAddr:     env("HMDP_SERVER_ADDR", ":8081"),
		MySQLDSN:       env("HMDP_MYSQL_DSN", "root:zephyr123@tcp(127.0.0.1:3306)/heimadianping?charset=utf8mb4&parseTime=True&loc=Local"),
		RedisAddr:      env("HMDP_REDIS_ADDR", "localhost:6379"),
		RedisPassword:  env("HMDP_REDIS_PASSWORD", "zephyr123"),
		RedisDB:        envInt("HMDP_REDIS_DB", 0),
		ImageUploadDir: env("HMDP_IMAGE_UPLOAD_DIR", filepath.Clean(utils.DefaultImageUploadDir)),
	}
}

func (c Config) RedisOptions() *redis.Options {
	return &redis.Options{
		Addr:     c.RedisAddr,
		Password: c.RedisPassword,
		DB:       c.RedisDB,
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}