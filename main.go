package main

import (
	"context"
	"errors"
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
	"gin_study/internal/utils"

	"github.com/gin-contrib/sessions/redis"
)

func main() {
	cfg := config.Load()
	utils.InitLogger(cfg.LogLevel, cfg.LogFormat)

	db, err := database.OpenMySQL(cfg.MySQLDSN)
	if err != nil {
		utils.Log.Error("连接 MySQL 失败", "err", err)
		os.Exit(1)
	}

	rdb := database.OpenRedis(cfg)
	defer func() {
		if err := rdb.Close(); err != nil {
			utils.Log.Warn("关闭 Redis 连接失败", "err", err)
		}
	}()

	store, err := redis.NewStore(cfg.SessionMaxConn, "tcp", cfg.RedisAddr, "", cfg.RedisPassword, []byte(cfg.SessionSecret))
	if err != nil {
		utils.Log.Error("初始化Session存储失败", "err", err)
		os.Exit(1)
	}

	services := service.New(db, rdb)
	handlers := handler.New(services, cfg.ImageUploadDir)
	server := router.NewWithSession(cfg.ServerAddr, handlers, services.Cache, store)

	// 初始化布隆过滤器
	if err := service.InitBloomFilter(context.Background(), db, services.Cache); err != nil {
		utils.Log.Warn("布隆过滤器初始化失败", "err", err)
	}

	if err := service.InitSecKillVoucher2Redis(context.Background(), db, rdb); err != nil {
		utils.Log.Warn("预热秒杀券信息失败", "err", err)
	}

	// 启动异步订单消费者
	services.Voucher.StartAsyncOrderConsumer(context.Background())

	serverErrors := make(chan error, 1)
	go func() {
		utils.Log.Info("轻点评服务已启动", "addr", "http://localhost"+cfg.ServerAddr)
		serverErrors <- server.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			utils.Log.Error("HTTP 服务异常退出", "err", err)
			os.Exit(1)
		}
	case <-stop:
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		utils.Log.Warn("HTTP 服务关闭失败", "err", err)
	}
}
