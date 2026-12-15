package response

import "github.com/gin-gonic/gin"

type Result struct {
	Code      int         `json:"code"`
	Message   string      `json:"message"`
	Data      interface{} `json:"data,omitempty"`
	RequestID string      `json:"request_id,omitempty"`
}

func Success(c *gin.Context, data interface{}) {
	c.JSON(200, Result{
		Code:      200,
		Message:   "success",
		Data:      data,
		RequestID: getRequestID(c),
	})
}

func Fail(c *gin.Context, httpStatus, code int, message string) {
	c.JSON(httpStatus, Result{
		Code:      code,
		Message:   message,
		RequestID: getRequestID(c),
	})
}

func getRequestID(c *gin.Context) string {
	value, ok := c.Get("request_id")
	if !ok {
		return ""
	}
	id, _ := value.(string)
	return id
}
