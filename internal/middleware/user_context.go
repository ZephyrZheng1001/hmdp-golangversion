package middleware

import (
	"gin_study/internal/dto"
	"gin_study/internal/utils"

	"github.com/gin-gonic/gin"
)

func SetCurrentUser(c *gin.Context, user dto.UserDTO) {
	utils.SaveUser(c, user)
}

func CurrentUser(c *gin.Context) (dto.UserDTO, bool) {
	return utils.GetUser(c)
}
