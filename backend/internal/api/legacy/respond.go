package legacy

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
)

// fail 按原项目习惯返回错误：业务失败通常为 HTTP 500 + {"message"}；
// 限流保持 429；参数校验由调用方使用 malformed 返回 422。
// 不带 HTTP 状态码的错误只记录日志，不向客户端暴露内部细节。
func fail(c *gin.Context, err error) {
	var he *httpx.Error
	if errors.As(err, &he) {
		status := http.StatusInternalServerError
		if he.Status == http.StatusTooManyRequests {
			status = http.StatusTooManyRequests
		}
		c.AbortWithStatusJSON(status, gin.H{"message": he.Message()})
		return
	}
	slog.ErrorContext(c.Request.Context(), "兼容层请求处理失败", "path", c.Request.URL.Path, "err", err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"message": "服务器内部错误"})
}

// unauthorized 与原项目 User/Admin 中间件一致：HTTP 403，不泄露具体失败原因。
func unauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"message": "未登录或登陆已过期"})
}
