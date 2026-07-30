package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gin_study/internal/config"
	"gin_study/internal/database"
	"gin_study/internal/handler"
	"gin_study/internal/router"
	"gin_study/internal/service"

	"github.com/gin-contrib/sessions/redis"
)

func main() {
	cfg := config.Load()

	db, err := database.OpenMySQL(cfg.MySQLDSN)
	if err != nil {
		log.Fatalf("连接 MySQL 失败: %v", err)
	}

	rdb := database.OpenRedis(cfg)
	defer func() {
		if err := rdb.Close(); err != nil {
			log.Printf("关闭 Redis 连接失败: %v", err)
		}
	}()

	store, err := redis.NewStore(10, "tcp", cfg.RedisAddr, "", cfg.RedisPassword, []byte("hmdp-secret-key"))
	if err != nil {
		log.Fatalf("初始化Session存储失败: %v", err)
	}

	services := service.New(db, rdb)
	handlers := handler.New(services, cfg.ImageUploadDir)
	server := router.NewWithSession(cfg.ServerAddr, handlers, services.Cache, store)

	// 初始化布隆过滤器
	if err := service.InitBloomFilter(context.Background(), db, services.Cache); err != nil {
		log.Printf("布隆过滤器初始化失败: %v", err)
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("黑马点评服务已启动 http://localhost%s", cfg.ServerAddr)
		serverErrors <- server.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务异常退出: %v", err)
		}
	case <-stop:
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("HTTP 服务关闭失败: %v", err)
	}
}
