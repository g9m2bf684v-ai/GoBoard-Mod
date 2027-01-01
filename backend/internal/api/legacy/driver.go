// Package legacy 提供 V2Board / V3Board 旧客户端使用的 /api/v1 兼容层。
//
// 兼容层只复用 GoBoard 的业务服务，不复制鉴权逻辑：用户接口要求用户端 JWT，
// 管理接口要求管理员 JWT（或 is_admin 账号），并始终执行与原生接口相同的
// 会话/封禁检查。旧 v3board 登录令牌优先按 session.legacy_guid 校验，只有
// 未导入的会话才会回退到 Redis（legacy_sessions 开启时）。
package legacy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const inputKey = "legacy_input"

// input 按原项目 $request->input() 的方式合并 query 与 body。结果在请求内缓存，
// 使认证中间件和业务处理函数读取同一份参数（包括 auth_data）。
func input(c *gin.Context) map[string]any {
	if v, ok := c.Get(inputKey); ok {
		return v.(map[string]any)
	}
	out := make(map[string]any)
	for k, vs := range c.Request.URL.Query() {
		if len(vs) > 0 {
			out[k] = vs[len(vs)-1]
		}
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err == nil {
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		if len(body) > 0 {
			switch c.ContentType() {
			case "application/json":
				var decoded map[string]any
				if json.Unmarshal(body, &decoded) == nil {
					for k, v := range decoded {
						out[k] = v
					}
				}
			case "application/x-www-form-urlencoded":
				if form, err := url.ParseQuery(string(body)); err == nil {
					for k, vs := range form {
						if len(vs) > 0 {
							out[k] = vs[len(vs)-1]
						}
					}
				}
			}
		}
	}
	c.Set(inputKey, out)
	return out
}

func text(in map[string]any, key string) string {
	switch v := in[key].(type) {
	case string:
		return v
	case nil:
		return ""
	case []byte:
		return string(v)
	default:
		return fmt.Sprint(v)
	}
}

func boolean(in map[string]any, key string) bool {
	switch v := in[key].(type) {
	case bool:
		return v
	case string:
		return v == "1" || strings.EqualFold(v, "true")
	case float64:
		return v != 0
	default:
		return false
	}
}

func number(in map[string]any, key string) (int64, bool) {
	switch v := in[key].(type) {
	case float64:
		return int64(v), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n, err == nil
	case int64:
		return v, true
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	case nil:
		return 0, false
	default:
		return 0, false
	}
}

// malformed 返回原项目表单校验失败时的 422 响应。
func malformed(c *gin.Context, field, message string) {
	c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{
		"message": "请求参数不正确",
		"errors":  map[string][]string{field: {message}},
	})
}

func ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"data": data})
}
