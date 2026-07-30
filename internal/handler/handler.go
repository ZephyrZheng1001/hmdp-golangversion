package handler

import (
	"gin_study/internal/dto"
	"gin_study/internal/service"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	services       *service.Services
	imageUploadDir string
}

func New(services *service.Services, imageUploadDir string) *Handler {
	return &Handler{services: services, imageUploadDir: imageUploadDir}
}

func javaStringHash(value string) int32 {
	var hash int32
	for _, char := range value {
		hash = 31*hash + int32(char)
	}
	return hash
}

func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		parameterError(c)
		return 0, false
	}
	return id, true
}

func currentPage(c *gin.Context) (int, bool) {
	value := c.DefaultQuery("current", "1")
	current, err := strconv.Atoi(value)
	if err != nil || current < 1 {
		parameterError(c)
		return 0, false
	}
	return current, true
}

func okEmpty(c *gin.Context) {
	c.JSON(http.StatusOK, dto.OK())
}

func okResult(c *gin.Context, data any) {
	c.JSON(http.StatusOK, dto.OKWithData(data))
}

func parameterError(c *gin.Context) {
	c.JSON(http.StatusBadRequest, dto.Fail("参数错误"))
}

func serverError(c *gin.Context, err error) {
	_ = c.Error(err)
	c.JSON(http.StatusOK, dto.Fail("服务器异常"))
}
