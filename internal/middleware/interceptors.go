package middleware

import (
	"gin_study/internal/dto"
	"gin_study/internal/utils"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// UserContextInterceptor 第一层拦截器：拦截所有路径，预处理用户信息
func UserContextInterceptor(cache *utils.CacheUtil) gin.HandlerFunc {
	return func(c *gin.Context) {
		var token string

		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.ToLower(parts[0]) == "bearer" {
				token = parts[1]
			}
		}

		if token == "" {
			cookieToken, err := c.Cookie("token")
			if err == nil && cookieToken != "" {
				token = cookieToken
			}
		}

		if token != "" {
			tokenKey := utils.LoginUserKeyPrefix + token
			userData, err := cache.HGetAll(c.Request.Context(), tokenKey)
			if err == nil && len(userData) > 0 {
				userID, _ := strconv.ParseInt(userData["id"], 10, 64)
				user := dto.UserDTO{
					ID:       userID,
					NickName: userData["nickname"],
					Icon:     userData["icon"],
				}
				SetCurrentUser(c, user)
				_ = cache.Expire(c.Request.Context(), tokenKey, utils.LoginUserTTL)
			}
		}

		c.Next()
	}
}

// LoginInterceptor 第二层拦截器：只拦截需要登录的路径，检查用户是否存在
func LoginInterceptor() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, exists := CurrentUser(c)
		if !exists {
			c.JSON(200, dto.Fail("请先登录"))
			c.Abort()
			return
		}
		c.Next()
	}
}
