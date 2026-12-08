package handlers

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

// bindJSON decodes the request body into dst. On failure it answers 400
// with the given message key and returns false.
func bindJSON(c *gin.Context, dst any, message string) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		apiBadRequest(c, message)
		return false
	}
	return true
}

// pathInt reads an integer path parameter. On failure it answers 400 with
// the given message key and returns false.
func pathInt(c *gin.Context, name, message string) (int, bool) {
	id, err := strconv.Atoi(c.Param(name))
	if err != nil {
		apiBadRequest(c, message)
		return 0, false
	}
	return id, true
}
