package config

import (
	"os"
	"path/filepath"
	"strconv"

	"gin_study/internal/utils"

	"github.com/go-redis/redis/v8"
	"github.com/goccy/go-yaml"
)

// Config 服务配置。加载优先级：代码默认值 < config.yaml < 环境变量。
type Config struct {
	ServerAddr     string
	MySQLDSN       string
	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	SessionSecret  string
	SessionMaxConn int
	ImageUploadDir string
	LogLevel       string
	LogFormat      string
}

// fileConfig 对应 config.yaml 的结构。
type fileConfig struct {
	Server struct {
		Addr string `yaml:"addr"`
	} `yaml:"server"`
	MySQL struct {
		DSN string `yaml:"dsn"`
	} `yaml:"mysql"`
	Redis struct {
		Addr     string `yaml:"addr"`
		Password string `yaml:"password"`
		DB       int    `yaml:"db"`
	} `yaml:"redis"`
	Session struct {
		Secret  string `yaml:"secret"`
		MaxConn int    `yaml:"max_conns"`
	} `yaml:"session"`
	Upload struct {
		ImageDir string `yaml:"image_dir"`
	} `yaml:"upload"`
	Log struct {
		Level  string `yaml:"level"`
		Format string `yaml:"format"`
	} `yaml:"log"`
}

// Load 加载配置：优先读取 config.yaml（可用 HMDP_CONFIG_PATH 指定路径），
// 再用环境变量覆盖，最后回退到代码默认值。
func Load() Config {
	cfg := Config{
		ServerAddr:     ":8081",
		MySQLDSN:       "root:zephyr123@tcp(127.0.0.1:3306)/heimadianping?charset=utf8mb4&parseTime=True&loc=Local",
		RedisAddr:      "localhost:6379",
		RedisPassword:  "zephyr123",
		RedisDB:        0,
		SessionSecret:  "hmdp-secret-key",
		SessionMaxConn: 10,
		ImageUploadDir: filepath.Clean(utils.DefaultImageUploadDir),
		LogLevel:       "info",
		LogFormat:      "text",
	}

	if path := configPath(); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			var fc fileConfig
			if err := yaml.Unmarshal(data, &fc); err == nil {
				mergeFile(&cfg, fc)
			}
		}
	}

	// 环境变量覆盖
	cfg.ServerAddr = env("HMDP_SERVER_ADDR", cfg.ServerAddr)
	cfg.MySQLDSN = env("HMDP_MYSQL_DSN", cfg.MySQLDSN)
	cfg.RedisAddr = env("HMDP_REDIS_ADDR", cfg.RedisAddr)
	cfg.RedisPassword = env("HMDP_REDIS_PASSWORD", cfg.RedisPassword)
	cfg.RedisDB = envInt("HMDP_REDIS_DB", cfg.RedisDB)
	cfg.SessionSecret = env("HMDP_SESSION_SECRET", cfg.SessionSecret)
	cfg.ImageUploadDir = env("HMDP_IMAGE_UPLOAD_DIR", cfg.ImageUploadDir)
	cfg.LogLevel = env("HMDP_LOG_LEVEL", cfg.LogLevel)
	cfg.LogFormat = env("HMDP_LOG_FORMAT", cfg.LogFormat)

	return cfg
}

func configPath() string {
	if p := os.Getenv("HMDP_CONFIG_PATH"); p != "" {
		return p
	}
	if _, err := os.Stat("config.yaml"); err == nil {
		return "config.yaml"
	}
	return ""
}

func mergeFile(cfg *Config, fc fileConfig) {
	if fc.Server.Addr != "" {
		cfg.ServerAddr = fc.Server.Addr
	}
	if fc.MySQL.DSN != "" {
		cfg.MySQLDSN = fc.MySQL.DSN
	}
	if fc.Redis.Addr != "" {
		cfg.RedisAddr = fc.Redis.Addr
	}
	if fc.Redis.Password != "" {
		cfg.RedisPassword = fc.Redis.Password
	}
	if fc.Redis.DB > 0 {
		cfg.RedisDB = fc.Redis.DB
	}
	if fc.Session.Secret != "" {
		cfg.SessionSecret = fc.Session.Secret
	}
	if fc.Session.MaxConn > 0 {
		cfg.SessionMaxConn = fc.Session.MaxConn
	}
	if fc.Upload.ImageDir != "" {
		cfg.ImageUploadDir = filepath.Clean(fc.Upload.ImageDir)
	}
	if fc.Log.Level != "" {
		cfg.LogLevel = fc.Log.Level
	}
	if fc.Log.Format != "" {
		cfg.LogFormat = fc.Log.Format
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
