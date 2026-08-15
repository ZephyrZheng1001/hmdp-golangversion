package router

import (
	"net/http"
	"time"

	"gin_study/internal/dto"
	"gin_study/internal/handler"
	"gin_study/internal/middleware"
	"gin_study/internal/utils"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// RouterBuilder 路由构建器
type RouterBuilder struct {
	engine   *gin.Engine
	handlers *handler.Handler
	cache    *utils.CacheUtil
}

// NewRouterBuilder 创建路由构建器
func NewRouterBuilder(h *handler.Handler, cache *utils.CacheUtil) *RouterBuilder {
	engine := gin.New()
	engine.Use(gin.Logger(), gin.CustomRecovery(func(c *gin.Context, recovered any) {
		utils.Log.Error("请求处理发生异常", "path", c.Request.URL.Path, "err", recovered)
		c.AbortWithStatusJSON(http.StatusOK, dto.Fail("服务器异常"))
	}))

	return &RouterBuilder{
		engine:   engine,
		handlers: h,
		cache:    cache,
	}
}

// Build 构建路由并返回 http.Server
func (rb *RouterBuilder) Build(address string, middlewares ...gin.HandlerFunc) *http.Server {
	rb.engine.Use(middlewares...)

	// 第一层拦截器，预处理用户信息
	rb.engine.Use(middleware.UserContextInterceptor(rb.cache))

	rb.registerPublicRoutes()
	rb.registerAuthRoutes()

	return &http.Server{
		Addr:              address,
		Handler:           rb.engine,
		ReadHeaderTimeout: 5 * time.Second,
	}
}

// registerPublicRoutes 注册公开路由（无需登录）
func (rb *RouterBuilder) registerPublicRoutes() {
	public := rb.engine.Group("")

	// 用户相关
	public.POST("/user/code", rb.handlers.SendCode)
	public.POST("/user/login", rb.handlers.Login)
	public.GET("/user/:id", rb.handlers.UserById)
	public.GET("/user/info/:id", rb.handlers.UserInfo)
	// 店铺相关
	public.GET("/shop/:id", rb.handlers.ShopByID)
	public.GET("/shop/of/type", rb.handlers.ShopsByType)
	public.GET("/shop/of/name", rb.handlers.ShopsByName)
	public.GET("/shop-type/list", rb.handlers.ShopTypes)
	public.POST("/shop", rb.handlers.CreateShop)
	public.PUT("/shop", rb.handlers.UpdateShop)

	// 优惠券相关
	public.GET("/voucher/list/:shopId", rb.handlers.VouchersByShop)
	public.POST("/voucher", rb.handlers.CreateVoucher)
	public.POST("/voucher/seckill", rb.handlers.CreateSeckillVoucher)
	// 博客相关
	public.GET("/blog/hot", rb.handlers.HotBlogs)
	public.GET("/blog/:id", rb.handlers.BlogById)
	public.GET("/blog/likes/:id", rb.handlers.LikedBlogUsers)
	public.GET("/blog/of/user", rb.handlers.BlogsByUser)

	// 关注相关
	public.GET("/follow/or/not/:id", rb.handlers.FollowOrNot)
}

// registerAuthRoutes 注册需要登录的路由
func (rb *RouterBuilder) registerAuthRoutes() {
	auth := rb.engine.Group("")
	auth.Use(middleware.LoginInterceptor())

	// 用户相关
	user := auth.Group("/user")
	{
		user.GET("/me", rb.handlers.UserMe)
		user.POST("/logout", rb.handlers.Logout)
		user.POST("/sign", rb.handlers.Sign)
		user.GET("/sign/count", rb.handlers.SignCount)
	}

	// 关注相关
	follow := auth.Group("/follow")
	{
		follow.PUT("/:id/true", rb.handlers.Follow)
		follow.PUT("/:id/false", rb.handlers.UnFollow)
		follow.GET("/common/:id", rb.handlers.Common)
	}
	// 博客相关
	blog := auth.Group("/blog")
	{
		blog.POST("", rb.handlers.CreateBlog)
		blog.PUT("/like/:id", rb.handlers.LikeBlog)
		blog.GET("/of/me", rb.handlers.MyBlogs)
		blog.GET("/of/follow", rb.handlers.BlogsOfFollow)
	}

	// 优惠券订单相关
	voucherOrder := auth.Group("/voucher-order")
	{
		voucherOrder.POST("/seckill/:id", rb.handlers.SeckillVoucher)
		voucherOrder.POST("/seckill/async/:id", rb.handlers.AsyncSecKillVoucher)
	}

	// 上传相关
	upload := auth.Group("/upload")
	{
		upload.POST("/blog", rb.handlers.UploadBlogImage)
		upload.GET("/blog/delete", rb.handlers.DeleteBlogImage)
	}
}

// New 创建路由（兼容旧接口）
func New(address string, h *handler.Handler, cache *utils.CacheUtil, middlewares ...gin.HandlerFunc) *http.Server {
	return NewRouterBuilder(h, cache).Build(address, middlewares...)
}

// NewWithSession 带 session 支持的路由初始化
func NewWithSession(address string, h *handler.Handler, cache *utils.CacheUtil, store sessions.Store) *http.Server {
	return NewRouterBuilder(h, cache).Build(address, sessions.Sessions("hmdp-session", store))
}
