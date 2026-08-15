package handler

import (
	"gin_study/internal/dto"
	"gin_study/internal/middleware"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func (h *Handler) UserById(c *gin.Context) {
	userId, ok := pathID(c)
	if !ok {
		parameterError(c)
	}
	user, err := h.services.User.ById(c.Request.Context(), userId)
	if err != nil {
		serverError(c, err)
	}
	okResult(c, user)
}

func (h *Handler) UserMe(c *gin.Context) {
	user, ok := middleware.CurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, dto.Fail("请先登录"))
		return
	}
	okResult(c, user)
}

func (h *Handler) UserInfo(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	info, err := h.services.User.Info(c.Request.Context(), id)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, info)
}

func (h *Handler) SendCode(c *gin.Context) {
	phone := c.Query("phone")
	if phone == "" {
		parameterError(c)
		return
	}

	result, err := h.services.User.SendCode(c.Request.Context(), phone)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, result)
}

func (h *Handler) Login(c *gin.Context) {
	var loginForm dto.LoginFormDTO
	if err := c.ShouldBindJSON(&loginForm); err != nil {
		parameterError(c)
		return
	}

	result, err := h.services.User.Login(c.Request.Context(), loginForm)
	if err != nil {
		serverError(c, err)
		return
	}

	if result.Success {
		token := result.Data.(string)
		c.SetCookie("token", token, 3600*24*7, "/", "", false, true)
	}

	okResult(c, result)
}

func (h *Handler) Sign(c *gin.Context) {
	user, ok := middleware.CurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, dto.Fail("请先登录"))
		return
	}
	if err := h.services.User.Sign(c.Request.Context(), user.ID); err != nil {
		serverError(c, err)
		return
	}
	okEmpty(c)
}

func (h *Handler) SignCount(c *gin.Context) {
	user, ok := middleware.CurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, dto.Fail("请先登录"))
		return
	}
	count, err := h.services.User.SignCount(c.Request.Context(), user.ID)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, count)
}

func (h *Handler) Logout(c *gin.Context) {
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

	if token == "" {
		c.JSON(http.StatusOK, dto.Fail("未登录"))
		return
	}

	err := h.services.User.Logout(c.Request.Context(), token)
	if err != nil {
		serverError(c, err)
		return
	}

	c.SetCookie("token", "", -1, "/", "", false, true)
	okEmpty(c)
}
