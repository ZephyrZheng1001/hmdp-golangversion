package utils

import (
	"gin_study/internal/dto"

	"github.com/gin-gonic/gin"
)

const currentUserKey = "currentUser"

// SaveUser stores a user in the current HTTP request. A gin.Context provides
// the request-local lifetime that ThreadLocal provided in the Java service.
func SaveUser(c *gin.Context, user dto.UserDTO) {
	c.Set(currentUserKey, user)
}

func GetUser(c *gin.Context) (dto.UserDTO, bool) {
	value, exists := c.Get(currentUserKey)
	if !exists {
		return dto.UserDTO{}, false
	}
	user, ok := value.(dto.UserDTO)
	return user, ok
}

func RemoveUser(c *gin.Context) {
	c.Set(currentUserKey, nil)
}
