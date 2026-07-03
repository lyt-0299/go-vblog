package response

import (
	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/requestid"
)

type Body struct {
	RequestID string `json:"request_id,omitempty"`
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data,omitempty"`
}

func Success(c *gin.Context, data any) {
	JSON(c, 200, 0, "ok", data)
}

func Created(c *gin.Context, data any) {
	JSON(c, 201, 0, "created", data)
}

func JSON(c *gin.Context, httpStatus int, code int, message string, data any) {
	c.JSON(httpStatus, Body{
		RequestID: getRequestID(c),
		Code:      code,
		Message:   message,
		Data:      data,
	})
}

func Error(c *gin.Context, httpStatus int, code int, message string) {
	c.JSON(httpStatus, Body{
		RequestID: getRequestID(c),
		Code:      code,
		Message:   message,
	})
}

func getRequestID(c *gin.Context) string {
	value, exists := c.Get(requestid.ContextKey)
	if !exists {
		return ""
	}
	requestID, _ := value.(string)
	return requestID
}
