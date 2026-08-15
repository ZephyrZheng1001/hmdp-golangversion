package handler

import (
	"gin_study/internal/dto"
	"gin_study/internal/middleware"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) Follow(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	followedUserid := uint64(id)
	user, ok := middleware.CurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, dto.Fail("请先登录"))
		return
	}

	err := h.services.Follow.Follow(c.Request.Context(), user.ID, followedUserid)
	if err != nil {
		serverError(c, err)
		return
	}
	okEmpty(c)
}

func (h *Handler) UnFollow(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	followedUserid := uint64(id)
	user, ok := middleware.CurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, dto.Fail("请先登录"))
		return
	}

	err := h.services.Follow.UnFollow(c.Request.Context(), user.ID, followedUserid)
	if err != nil {
		serverError(c, err)
		return
	}
	okEmpty(c)
}

func (h *Handler) Common(c *gin.Context) {
	user, ok := middleware.CurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, dto.Fail("请先登录"))
		return
	}
	userId, ok := pathID(c)
	if !ok {
		return
	}
	users, err := h.services.Follow.Common(c.Request.Context(), userId, user.ID)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, users)
}

func (h *Handler) FollowOrNot(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	followedUserId := uint64(id)
	user, ok := middleware.CurrentUser(c)
	if !ok {
		okResult(c, nil)
		return
	}

	followed, err := h.services.Follow.FollowOrNot(c.Request.Context(), user.ID, followedUserId)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, followed)
}
