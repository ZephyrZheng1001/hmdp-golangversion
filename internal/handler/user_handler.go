package handler

import (
	"gin_study/internal/dto"
	"gin_study/internal/middleware"
	"net/http"

	"github.com/gin-gonic/gin"
)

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
	c.JSON(http.StatusOK, result)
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

	c.JSON(http.StatusOK, result)
}