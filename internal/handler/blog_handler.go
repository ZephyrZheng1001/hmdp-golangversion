package handler

import (
	"errors"
	"fmt"
	"gin_study/internal/dto"
	"gin_study/internal/middleware"
	"gin_study/internal/model"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (h *Handler) CreateBlog(c *gin.Context) {
	user, exists := middleware.CurrentUser(c)
	if !exists {
		c.JSON(http.StatusOK, dto.Fail("服务器异常"))
		return
	}
	var blog model.Blog
	if err := c.ShouldBindJSON(&blog); err != nil {
		parameterError(c)
		return
	}
	blog.UserID = &user.ID
	if err := h.services.Blog.Create(c.Request.Context(), &blog); err != nil {
		serverError(c, err)
		return
	}
	okResult(c, blog.ID)
}

func (h *Handler) BlogById(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var userID int64
	if user, exists := middleware.CurrentUser(c); exists {
		userID = user.ID
	}
	blog, err := h.services.Blog.ById(c.Request.Context(), id, userID)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, blog)
}

func (h *Handler) LikeBlog(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	// 获取当前用户id
	user, exists := middleware.CurrentUser(c)
	if !exists {
		return
	}
	if err := h.services.Blog.Like(c.Request.Context(), id, user.ID); err != nil {
		serverError(c, err)
		return
	}
	okEmpty(c)
}

func (h *Handler) MyBlogs(c *gin.Context) {
	user, exists := middleware.CurrentUser(c)
	if !exists {
		c.JSON(http.StatusOK, dto.Fail("服务器异常"))
		return
	}
	current, ok := currentPage(c)
	if !ok {
		return
	}
	blogs, err := h.services.Blog.ByUser(c.Request.Context(), user.ID, current)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, blogs)
}

// LikedBlogUsers 获取点赞了指定博客的用户列表（Top5）
func (h *Handler) LikedBlogUsers(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	users, err := h.services.Blog.LikedUsers(c.Request.Context(), id)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, users)
}

func (h *Handler) HotBlogs(c *gin.Context) {
	current, ok := currentPage(c)
	if !ok {
		return
	}
	var userID int64
	if user, exists := middleware.CurrentUser(c); exists {
		userID = user.ID
	}
	blogs, err := h.services.Blog.Hot(c.Request.Context(), current, userID)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, blogs)
}

// BlogsOfFollow 查询当前用户收件箱（关注的人的探店笔记），滚动分页
func (h *Handler) BlogsOfFollow(c *gin.Context) {
	user, exists := middleware.CurrentUser(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, dto.Fail("请先登录"))
		return
	}
	lastId, err := strconv.ParseInt(c.DefaultQuery("lastId", "0"), 10, 64)
	if err != nil || lastId < 0 {
		parameterError(c)
		return
	}
	result, err := h.services.Blog.Feed(c.Request.Context(), user.ID, lastId)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, result)
}

func (h *Handler) BlogsByUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Query("id"), 10, 64)
	if err != nil {
		parameterError(c)
		return
	}
	current, ok := currentPage(c)
	if !ok {
		return
	}
	blogs, err := h.services.Blog.ByUser(c.Request.Context(), id, current)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, blogs)
}

func (h *Handler) UploadBlogImage(c *gin.Context) {
	image, err := c.FormFile("file")
	if err != nil {
		parameterError(c)
		return
	}
	fileName, err := createImageName(image.Filename)
	if err != nil {
		serverError(c, err)
		return
	}
	target, err := h.imagePath(fileName)
	if err != nil {
		serverError(c, err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		serverError(c, err)
		return
	}
	if err := c.SaveUploadedFile(image, target); err != nil {
		serverError(c, fmt.Errorf("文件上传失败: %w", err))
		return
	}
	okResult(c, fileName)
}

func (h *Handler) DeleteBlogImage(c *gin.Context) {
	target, err := h.imagePath(c.Query("name"))
	if err != nil {
		c.JSON(http.StatusOK, dto.Fail("错误的文件名称"))
		return
	}
	info, err := os.Stat(target)
	if err == nil && info.IsDir() {
		c.JSON(http.StatusOK, dto.Fail("错误的文件名称"))
		return
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		serverError(c, err)
		return
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		serverError(c, err)
		return
	}
	okEmpty(c)
}
